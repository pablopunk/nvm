import AppKit
import CoreGraphics
import Darwin
import Foundation
import ImageIO

// The screen command answers from the system window list and the Screen Recording status, never from Accessibility.
// resolve names an app's frontmost window for a question; capture validates that window, captures it alone in this
// process, validates it again and only then writes the picture.
let screenUsage =
  "Usage: macos-selected-text screen <resolve <pid> <bundle>|capture <pid> <launch> <window> <dst>>"
let screenUsageResponse = WindowResponse(code: .error, message: screenUsage)

func runScreenCommand(_ arguments: [String]) -> Never {
  emitWindowResponse(screenCommandResponse(arguments))
}

func screenCommandResponse(_ arguments: [String]) -> WindowResponse {
  switch arguments.first ?? "" {
  case "resolve": return resolveScreenWindowResponse(arguments)
  case "capture": return captureScreenWindowResponse(arguments)
  default: return screenUsageResponse
  }
}

// resolveScreenWindowResponse names the frontmost visible window of the process, before any layer filtering, and says
// whether it is a normal window. A floating panel, or a window attached inside another of the app's windows such as a
// sheet, is not: the Go side refuses it rather than read a window behind it.
func resolveScreenWindowResponse(_ arguments: [String]) -> WindowResponse {
  guard arguments.count == 3, let pid = pid_t(arguments[1]) else { return screenUsageResponse }
  guard let launch = processLaunch(pid), isSameApp(pid, bundle: arguments[2]) else {
    return targetLostResponse
  }
  let owned = onScreenWindowsFrontToBack().filter { isVisibleWindow($0, ownedBy: pid) }
  guard let front = owned.first, let number = front[kCGWindowNumber as String] as? Int else {
    return noWindowResponse("The app shows no window on screen")
  }
  let normal = isNormalLayer(front) && !isAttachedInsideAnotherWindow(front, of: owned.dropFirst())
  return WindowResponse(
    code: .ok,
    data: [
      "window": number,
      "pid": Int(pid),
      "launch": launch,
      "app": front[kCGWindowOwnerName as String] as? String ?? "",
      "title": front[kCGWindowName as String] as? String ?? "",
      "normal": normal,
    ]
  )
}

// captureScreenWindowResponse fails closed unless Screen Recording is granted and the window is the one the user was
// asked about, both before and after the capture. The expected title comes on standard input. The picture stays in
// memory until the second check passes, so a window that changed meanwhile leaves nothing on disk.
func captureScreenWindowResponse(_ arguments: [String]) -> WindowResponse {
  guard
    arguments.count == 5,
    let pid = pid_t(arguments[1]),
    let launch = Int64(arguments[2]),
    let number = CGWindowID(arguments[3])
  else {
    return screenUsageResponse
  }
  let target = AskedWindow(pid: pid, launch: launch, number: number, title: expectedTitleFromInput())
  guard CGPreflightScreenCaptureAccess() else {
    return WindowResponse(code: .denied, message: "Nevermind does not have Screen Recording access")
  }
  if let mismatch = target.mismatch() { return mismatch }
  guard
    let image = CGWindowListCreateImage(
      .null, .optionIncludingWindow, number, [.boundsIgnoreFraming, .bestResolution])
  else {
    return WindowResponse(code: .error, message: "The window capture failed")
  }
  if let mismatch = target.mismatch() { return mismatch }
  guard let png = pngData(image), writeIntoExistingFile(png, path: arguments[4]) else {
    return WindowResponse(code: .error, message: "The window capture could not be saved")
  }
  return WindowResponse(code: .ok, data: ["outcome": "written"])
}

// AskedWindow is the window the user was asked about: the same process launch, window number and title.
struct AskedWindow {
  let pid: pid_t
  let launch: Int64
  let number: CGWindowID
  let title: String

  // mismatch is why the window is no longer the asked one, or nil. A window closed, hidden, moved to another space or
  // owned by another launch is lost; one that only shows another title has changed.
  func mismatch() -> WindowResponse? {
    guard
      processLaunch(pid) == launch,
      let window = (CGWindowListCopyWindowInfo(.optionIncludingWindow, number) as? [[String: Any]])?.first,
      window[kCGWindowNumber as String] as? Int == Int(number),
      isVisibleWindow(window, ownedBy: pid),
      isNormalLayer(window),
      window[kCGWindowIsOnscreen as String] as? Bool == true
    else {
      return targetLostResponse
    }
    if window[kCGWindowName as String] as? String ?? "" != title {
      return WindowResponse(code: .ok, data: ["outcome": "title-changed"])
    }
    return nil
  }
}

func expectedTitleFromInput() -> String {
  String(decoding: FileHandle.standardInput.readDataToEndOfFile(), as: UTF8.self)
}

func onScreenWindowsFrontToBack() -> [[String: Any]] {
  (CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID)
    as? [[String: Any]]) ?? []
}

// isSameApp checks the process is still the app the palette recorded, so a PID given to another app never matches.
func isSameApp(_ pid: pid_t, bundle: String) -> Bool {
  guard let app = NSRunningApplication(processIdentifier: pid), !app.isTerminated else { return false }
  return bundle.isEmpty || app.bundleIdentifier == bundle
}

func isVisibleWindow(_ window: [String: Any], ownedBy pid: pid_t) -> Bool {
  guard window[kCGWindowOwnerPID as String] as? Int == Int(pid),
    (window[kCGWindowAlpha as String] as? Double ?? 1) > 0,
    let bounds = windowBounds(window)
  else {
    return false
  }
  return bounds.width > 1 && bounds.height > 1
}

func isNormalLayer(_ window: [String: Any]) -> Bool {
  window[kCGWindowLayer as String] as? Int == normalWindowLayer()
}

// isAttachedInsideAnotherWindow is true for a window that lies wholly inside another visible window of the same app,
// as a sheet or an attached panel does.
func isAttachedInsideAnotherWindow(_ window: [String: Any], of others: ArraySlice<[String: Any]>) -> Bool {
  guard let bounds = windowBounds(window) else { return true }
  return others.contains { other in
    guard let otherBounds = windowBounds(other) else { return false }
    return otherBounds.contains(bounds) && otherBounds != bounds
  }
}

func windowBounds(_ window: [String: Any]) -> CGRect? {
  guard let dictionary = window[kCGWindowBounds as String] as? NSDictionary else { return nil }
  return CGRect(dictionaryRepresentation: dictionary as CFDictionary)
}

func pngData(_ image: CGImage) -> Data? {
  let data = NSMutableData()
  guard let destination = CGImageDestinationCreateWithData(data, "public.png" as CFString, 1, nil) else {
    return nil
  }
  CGImageDestinationAddImage(destination, image, nil)
  return CGImageDestinationFinalize(destination) ? data as Data : nil
}

// writeIntoExistingFile writes into the private file the caller made, never creating one or following a link, so the
// picture keeps the file's owner-only mode.
func writeIntoExistingFile(_ data: Data, path: String) -> Bool {
  let descriptor = open(path, O_WRONLY | O_TRUNC | O_NOFOLLOW | O_CLOEXEC)
  guard descriptor >= 0 else { return false }
  defer { close(descriptor) }
  return data.withUnsafeBytes { buffer in
    var offset = 0
    while offset < buffer.count {
      let written = write(descriptor, buffer.baseAddress! + offset, buffer.count - offset)
      if written <= 0 { return false }
      offset += written
    }
    return true
  }
}

// processLaunch is when the process started, in microseconds since 1970, so a later process given the same PID
// never matches.
func processLaunch(_ pid: pid_t) -> Int64? {
  var info = kinfo_proc()
  var size = MemoryLayout<kinfo_proc>.stride
  var name: [Int32] = [CTL_KERN, KERN_PROC, KERN_PROC_PID, pid]
  guard sysctl(&name, u_int(name.count), &info, &size, nil, 0) == 0, size > 0, info.kp_proc.p_pid == pid
  else {
    return nil
  }
  let started = info.kp_proc.p_un.__p_starttime
  return Int64(started.tv_sec) * 1_000_000 + Int64(started.tv_usec)
}
