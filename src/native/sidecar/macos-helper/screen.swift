import AppKit
import CoreGraphics
import Darwin
import Foundation

// The screen command answers from the system window list and the Screen Recording status, never from Accessibility, so
// a summon can sample its window at once.
let screenUsage = "Usage: macos-selected-text screen <front <pid>|check <pid> <window> <launch>>"
let screenUsageResponse = WindowResponse(code: .error, message: screenUsage)

func runScreenCommand(_ arguments: [String]) -> Never {
  emitWindowResponse(screenCommandResponse(arguments))
}

func screenCommandResponse(_ arguments: [String]) -> WindowResponse {
  switch arguments.first ?? "" {
  case "front": return frontScreenWindowResponse(arguments)
  case "check": return checkScreenWindowResponse(arguments)
  default: return screenUsageResponse
  }
}

// frontScreenWindowResponse names the frontmost on-screen normal window of the process, with the process's launch.
func frontScreenWindowResponse(_ arguments: [String]) -> WindowResponse {
  guard arguments.count == 2, let pid = pid_t(arguments[1]) else { return screenUsageResponse }
  guard let launch = processLaunch(pid) else { return noWindowResponse("The app is not running") }
  let onScreen =
    (CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID)
      as? [[String: Any]]) ?? []
  guard
    let window = onScreen.first(where: { isNormalWindow($0, ownedBy: pid) }),
    let number = window[kCGWindowNumber as String] as? Int
  else {
    return noWindowResponse("The app shows no window on screen")
  }
  return WindowResponse(
    code: .ok,
    data: [
      "window": number,
      "pid": Int(pid),
      "launch": launch,
      "app": window[kCGWindowOwnerName as String] as? String ?? "",
      "title": window[kCGWindowName as String] as? String ?? "",
    ]
  )
}

// checkScreenWindowResponse fails closed unless Screen Recording is granted and the window still exists for the same
// process launch and is on screen: not closed, minimized or on another space. It answers the window's current title.
func checkScreenWindowResponse(_ arguments: [String]) -> WindowResponse {
  guard
    arguments.count == 4,
    let pid = pid_t(arguments[1]),
    let number = CGWindowID(arguments[2]),
    let launch = Int64(arguments[3])
  else {
    return screenUsageResponse
  }
  guard CGPreflightScreenCaptureAccess() else {
    return WindowResponse(code: .denied, message: "Nevermind does not have Screen Recording access")
  }
  guard
    processLaunch(pid) == launch,
    let window = (CGWindowListCopyWindowInfo(.optionIncludingWindow, number) as? [[String: Any]])?.first,
    window[kCGWindowNumber as String] as? Int == Int(number),
    window[kCGWindowOwnerPID as String] as? Int == Int(pid),
    window[kCGWindowIsOnscreen as String] as? Bool == true
  else {
    return targetLostResponse
  }
  return WindowResponse(code: .ok, data: ["title": window[kCGWindowName as String] as? String ?? ""])
}

func isNormalWindow(_ window: [String: Any], ownedBy pid: pid_t) -> Bool {
  window[kCGWindowOwnerPID as String] as? Int == Int(pid)
    && window[kCGWindowLayer as String] as? Int == normalWindowLayer()
    && (window[kCGWindowAlpha as String] as? Double ?? 1) > 0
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
