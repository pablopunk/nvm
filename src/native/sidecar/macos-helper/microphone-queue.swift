import AudioToolbox
import AVFoundation
import Foundation

// Open a single input queue at the device's rate, with short buffers for speech.
// The caller falls back to AVCaptureSession if the device refuses this setup.
final class QueuedMicrophone {
  private let input: AVAudioPCMBuffer
  private let writer: MicrophonePCMWriter
  private let queue = DispatchQueue(label: "nvm.microphone.pcm")
  private let firstAudio = DispatchSemaphore(value: 0)
  private var receivedAudio = false
  private var acceptsAudio = true

  init(device: AVCaptureDevice, target: AVAudioFormat) throws {
    guard
      let native = CMAudioFormatDescriptionGetStreamBasicDescription(device.activeFormat.formatDescription)?.pointee,
      native.mSampleRate > 0, native.mChannelsPerFrame > 0,
      let format = AVAudioFormat(
        commonFormat: .pcmFormatInt16, sampleRate: native.mSampleRate,
        channels: native.mChannelsPerFrame, interleaved: true
      ),
      let input = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: AVAudioFrameCount(native.mSampleRate / 50))
    else { throw microphoneQueueError(kAudioQueueErr_InvalidParameter) }
    self.input = input
    self.writer = MicrophonePCMWriter(target: target)

    var opened: AudioQueueRef?
    try checkMicrophoneQueue(AudioQueueNewInputWithDispatchQueue(&opened, format.streamDescription, 0, queue) {
      [weak self] queue, buffer, _, _, _ in
      self?.receive(queue, buffer: buffer)
    })
    guard let opened else { throw microphoneQueueError(kAudioQueueErr_InvalidParameter) }
    do {
      let uid = device.uniqueID as CFString
      try withUnsafePointer(to: uid) { pointer in
        try checkMicrophoneQueue(AudioQueueSetProperty(
          opened, kAudioQueueProperty_CurrentDevice, pointer, UInt32(MemoryLayout<CFString>.size)
        ))
      }
      let bytes = input.frameCapacity * format.streamDescription.pointee.mBytesPerFrame
      for _ in 0..<3 {
        var buffer: AudioQueueBufferRef?
        try checkMicrophoneQueue(AudioQueueAllocateBuffer(opened, bytes, &buffer))
        guard let buffer else { throw microphoneQueueError(kAudioQueueErr_InvalidParameter) }
        try checkMicrophoneQueue(AudioQueueEnqueueBuffer(opened, buffer, 0, nil))
      }
      try checkMicrophoneQueue(AudioQueueStart(opened, nil))
      // Some routes accept start but never deliver. Try AVCaptureSession within the host's readiness wait.
      if firstAudio.wait(timeout: .now() + .seconds(3)) == .timedOut {
        let stalled = queue.sync {
          acceptsAudio = receivedAudio
          return !receivedAudio
        }
        if stalled { throw microphoneQueueError(kAudioQueueErr_CannotStart) }
      }
    } catch {
      AudioQueueDispose(opened, true)
      throw error
    }
    AudioQueueAddPropertyListener(opened, kAudioQueueProperty_IsRunning, microphoneQueueRunningChanged, nil)
  }

  private func receive(_ queue: AudioQueueRef, buffer: AudioQueueBufferRef) {
    guard acceptsAudio else { return }
    let bytes = buffer.pointee.mAudioDataByteSize
    let bytesPerFrame = input.format.streamDescription.pointee.mBytesPerFrame
    input.frameLength = bytes / bytesPerFrame
    if bytes > 0, let destination = input.mutableAudioBufferList.pointee.mBuffers.mData {
      destination.copyMemory(from: buffer.pointee.mAudioData, byteCount: Int(bytes))
      if writer.write(input), !receivedAudio {
        receivedAudio = true
        firstAudio.signal()
      }
    }
    if AudioQueueEnqueueBuffer(queue, buffer, 0, nil) != noErr {
      fail("error: The microphone audio queue stopped")
    }
  }
}

private func microphoneQueueRunningChanged(
  _ context: UnsafeMutableRawPointer?, _ queue: AudioQueueRef, _ property: AudioQueuePropertyID
) {
  var running: UInt32 = 0
  var size = UInt32(MemoryLayout<UInt32>.size)
  if AudioQueueGetProperty(queue, property, &running, &size) == noErr, running == 0 {
    fail("error: The microphone audio queue stopped")
  }
}

private func checkMicrophoneQueue(_ status: OSStatus) throws {
  if status != noErr { throw microphoneQueueError(status) }
}

private func microphoneQueueError(_ status: OSStatus) -> NSError {
  NSError(domain: NSOSStatusErrorDomain, code: Int(status))
}
