import AVFoundation
import CoreAudio
import Foundation

// The microphone subcommands of the helper. `devices`, `access` and `request` answer with the window envelope;
// `stream` acknowledges selection with "PCM\n", then writes signed 16-bit little-endian PCM until its parent kills it.

func microphoneStatusName(_ status: AVAuthorizationStatus) -> String {
  switch status {
  case .authorized: return "allowed"
  case .notDetermined: return "not-determined"
  case .denied, .restricted: return "denied"
  @unknown default: return "denied"
  }
}

func microphoneAccessStatus() -> String {
  microphoneStatusName(AVCaptureDevice.authorizationStatus(for: .audio))
}

// requestMicrophoneAccess shows the system's microphone prompt when the user has not answered it yet, and waits for
// the answer. The Go side bounds the wait with its own deadline.
func requestMicrophoneAccess() -> String {
  guard AVCaptureDevice.authorizationStatus(for: .audio) == .notDetermined else {
    return microphoneAccessStatus()
  }
  let answered = DispatchSemaphore(value: 0)
  AVCaptureDevice.requestAccess(for: .audio) { _ in answered.signal() }
  answered.wait()
  return microphoneAccessStatus()
}

func microphoneDevicesData() -> [[String: Any]] {
  let defaultID = AVCaptureDevice.default(for: .audio)?.uniqueID
  return AVCaptureDevice.devices(for: .audio).map { device in
    [
      "id": device.uniqueID, "title": device.localizedName, "default": device.uniqueID == defaultID,
      "transport": microphoneTransport(device),
    ]
  }
}

private func microphoneTransport(_ device: AVCaptureDevice) -> String {
  switch UInt32(bitPattern: device.transportType) {
  case kAudioDeviceTransportTypeBluetooth, kAudioDeviceTransportTypeBluetoothLE: return "bluetooth"
  case kAudioDeviceTransportTypeBuiltIn, kAudioDeviceTransportTypeUSB: return "other"
  default: return ""
  }
}

func microphoneDevice(id: String) -> AVCaptureDevice? {
  if id.isEmpty || id == "default" { return AVCaptureDevice.default(for: .audio) }
  guard let device = AVCaptureDevice(uniqueID: id), device.hasMediaType(.audio) else { return nil }
  return device
}

func runMicrophoneCommand(_ arguments: [String]) -> Never {
  switch arguments.first ?? "" {
  case "devices": emitWindowResponse(WindowResponse(code: .ok, data: microphoneDevicesData()))
  case "access": emitWindowResponse(WindowResponse(code: .ok, data: ["status": microphoneAccessStatus()]))
  case "request": emitWindowResponse(WindowResponse(code: .ok, data: ["status": requestMicrophoneAccess()]))
  case "stream": runMicrophoneStream(Array(arguments.dropFirst()))
  default: fail("Usage: macos-selected-text microphone <devices|access|request|stream <device> <rate> <channels>>")
  }
}

// runMicrophoneStream prints the device's PCM until the process is killed. Refusals and missing devices go to stderr
// with a prefix the Go side maps to its errors.
func runMicrophoneStream(_ arguments: [String]) -> Never {
  guard arguments.count == 3, let rate = Double(arguments[1]), rate.isFinite, rate > 0,
    let channels = UInt32(arguments[2]), channels > 0,
    let target = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: rate, channels: channels, interleaved: true)
  else {
    fail("error: usage: microphone stream <device> <rate> <channels>", code: 1)
  }
  guard requestMicrophoneAccess() == "allowed" else {
    fail("denied: Microphone access is denied", code: 2)
  }
  guard let device = microphoneDevice(id: arguments[0]) else {
    fail("not-found: No microphone was found", code: 3)
  }
  FileHandle.standardOutput.write(Data("PCM\n".utf8))
  if let capture = try? QueuedMicrophone(device: device, target: target) {
    serveMicrophone(capture)
  }
  let streamer = MicrophoneStreamer(target: target)
  do {
    try streamer.start(device: device)
  } catch {
    fail("error: \(error.localizedDescription)", code: 1)
  }
  serveMicrophone(streamer)
}

private func serveMicrophone(_ capture: AnyObject) -> Never {
  // The callbacks need their capture object until the parent ends this single-stream process.
  _ = Unmanaged.passRetained(capture)
  dispatchMain()
}

final class MicrophoneStreamer: NSObject, AVCaptureAudioDataOutputSampleBufferDelegate {
  private let session = AVCaptureSession()
  private let output = AVCaptureAudioDataOutput()
  private let queue = DispatchQueue(label: "nvm.microphone.stream")
  private let writer: MicrophonePCMWriter

  init(target: AVAudioFormat) {
    writer = MicrophonePCMWriter(target: target)
    super.init()
  }

  func start(device: AVCaptureDevice) throws {
    let input = try AVCaptureDeviceInput(device: device)
    session.beginConfiguration()
    guard session.canAddInput(input), session.canAddOutput(output) else {
      session.commitConfiguration()
      throw NSError(domain: "nvm.microphone", code: 1, userInfo: [NSLocalizedDescriptionKey: "The microphone cannot be opened"])
    }
    session.addInput(input)
    session.addOutput(output)
    output.setSampleBufferDelegate(self, queue: queue)
    session.commitConfiguration()
    session.startRunning()
  }

  func captureOutput(_ output: AVCaptureOutput, didOutput sampleBuffer: CMSampleBuffer, from connection: AVCaptureConnection) {
    guard
      let description = CMSampleBufferGetFormatDescription(sampleBuffer),
      let streamDescription = CMAudioFormatDescriptionGetStreamBasicDescription(description),
      let inputFormat = AVAudioFormat(streamDescription: streamDescription)
    else { return }
    let frames = AVAudioFrameCount(CMSampleBufferGetNumSamples(sampleBuffer))
    guard frames > 0, let input = AVAudioPCMBuffer(pcmFormat: inputFormat, frameCapacity: frames) else { return }
    input.frameLength = frames
    guard
      CMSampleBufferCopyPCMDataIntoAudioBufferList(sampleBuffer, at: 0, frameCount: Int32(frames), into: input.mutableAudioBufferList) == noErr
    else { return }
    writer.write(input)
  }
}

final class MicrophonePCMWriter {
  private let target: AVAudioFormat
  private var converter: AVAudioConverter?
  private var output: AVAudioPCMBuffer?

  init(target: AVAudioFormat) {
    self.target = target
  }

  @discardableResult
  func write(_ input: AVAudioPCMBuffer) -> Bool {
    if input.format == target {
      return writeSamples(input)
    }
    if converter?.inputFormat != input.format {
      converter = AVAudioConverter(from: input.format, to: target)
    }
    let ratio = target.sampleRate / input.format.sampleRate
    let capacity = AVAudioFrameCount(Double(input.frameLength) * ratio) + 64
    if (output?.frameCapacity ?? 0) < capacity {
      output = AVAudioPCMBuffer(pcmFormat: target, frameCapacity: capacity)
    }
    guard let converter, let output else { return false }
    output.frameLength = 0
    var handedOver = false
    var conversionError: NSError?
    converter.convert(to: output, error: &conversionError) { _, status in
      if handedOver {
        status.pointee = .noDataNow
        return nil
      }
      handedOver = true
      status.pointee = .haveData
      return input
    }
    guard conversionError == nil else { return false }
    return writeSamples(output)
  }

  private func writeSamples(_ pcm: AVAudioPCMBuffer) -> Bool {
    guard pcm.frameLength > 0, let samples = pcm.int16ChannelData else { return false }
    let bytes = Int(pcm.frameLength) * Int(target.channelCount) * MemoryLayout<Int16>.size
    FileHandle.standardOutput.write(Data(bytes: samples[0], count: bytes))
    return true
  }
}
