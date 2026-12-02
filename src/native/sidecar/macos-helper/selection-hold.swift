import AppKit
import ApplicationServices
import Foundation

private let noFocusedElementExitCode: Int32 = 3
private let protectedTargetExitCode: Int32 = 6
private let maxHeldSelectionBytes = 1_000_000

private enum HeldTarget {
  case readable
  case protected
  case gone
}

private func focusedElement(of parent: AXUIElement) -> AXUIElement? {
  guard
    let value = attribute(parent, kAXFocusedUIElementAttribute as CFString),
    CFGetTypeID(value) == AXUIElementGetTypeID()
  else {
    return nil
  }
  return (value as! AXUIElement)
}

/// The focused chain from the app's focused element down to its deepest
/// focused descendant, the element a selection belongs to.
private func focusedChain(from root: AXUIElement) -> [AXUIElement] {
  var chain = [root]
  for _ in 0..<8 {
    guard
      let current = chain.last,
      let next = focusedElement(of: current),
      !CFEqual(next, current)
    else {
      break
    }
    chain.append(next)
  }
  return chain
}

private func isSecureField(_ element: AXUIElement) -> Bool {
  let role = attribute(element, kAXRoleAttribute as CFString) as? String
  let subrole = attribute(element, kAXSubroleAttribute as CFString) as? String
  return role == "AXSecureTextField"
    || subrole == (kAXSecureTextFieldSubrole as String)
}

/// Runs before any selected-text or value query: a leaf that no longer
/// exists is gone, and a leaf without a role, or a secure field anywhere in
/// the focused chain, is protected, even under a document that exposes
/// selection attributes of its own.
private func classify(_ chain: [AXUIElement]) -> HeldTarget {
  guard let leaf = chain.last else { return .gone }
  var role: AnyObject?
  let result = AXUIElementCopyAttributeValue(
    leaf,
    kAXRoleAttribute as CFString,
    &role
  )
  if result == .invalidUIElement { return .gone }
  guard result == .success, (role as? String) != nil else { return .protected }
  return chain.contains(where: isSecureField) ? .protected : .readable
}

private func focusedWindowTitle(_ app: AXUIElement) -> String {
  guard
    let value = attribute(app, kAXFocusedWindowAttribute as CFString),
    CFGetTypeID(value) == AXUIElementGetTypeID()
  else {
    return ""
  }
  let title = attribute(value as! AXUIElement, kAXTitleAttribute as CFString)
  return title as? String ?? ""
}

private func isSameInstance(_ pid: pid_t, launched: Date) -> Bool {
  guard let current = NSRunningApplication(processIdentifier: pid) else {
    return false
  }
  return !current.isTerminated && current.launchDate == launched
}

private func writeLine(_ line: String) {
  FileHandle.standardOutput.write(Data("\(line)\n".utf8))
}

private func writeSource(
  _ app: NSRunningApplication,
  launched: Date,
  appElement: AXUIElement
) {
  let source: [String: Any] = [
    "pid": Int(app.processIdentifier),
    "launched": String(launched.timeIntervalSince1970),
    "bundle": app.bundleIdentifier ?? "",
    "name": app.localizedName ?? "",
    "window": focusedWindowTitle(appElement),
  ]
  guard
    let data = try? JSONSerialization.data(withJSONObject: source),
    let line = String(data: data, encoding: .utf8)
  else {
    fail("Could not describe the held app")
  }
  writeLine(line)
}

private func replyToRead(
  _ pid: pid_t,
  launched: Date,
  chain: [AXUIElement]
) {
  guard isSameInstance(pid, launched: launched) else {
    writeLine("gone")
    return
  }
  switch classify(chain) {
  case .gone:
    writeLine("gone")
  case .protected:
    writeLine("protected")
  case .readable:
    guard let leaf = chain.last, let text = selectedText(leaf) else {
      writeLine("none")
      return
    }
    let bounded = String(
      decoding: text.utf8.prefix(maxHeldSelectionBytes),
      as: UTF8.self
    )
    let data = Data(bounded.utf8)
    writeLine("text \(data.count)")
    FileHandle.standardOutput.write(data)
  }
}

/// Holds the focused element of the frontmost app for as long as stdin stays
/// open. It prints who it holds, never what the element holds, then answers
/// each "read" line from that element alone: focus is never resolved again.
func holdFocusedSelection() -> Never {
  guard
    let app = NSWorkspace.shared.frontmostApplication,
    let launched = app.launchDate
  else {
    exit(noFocusedElementExitCode)
  }
  let pid = app.processIdentifier
  let appElement = AXUIElementCreateApplication(pid)
  AXUIElementSetAttributeValue(
    appElement,
    "AXManualAccessibility" as CFString,
    kCFBooleanTrue
  )
  guard let focused = focusedElement(of: appElement) else {
    exit(noFocusedElementExitCode)
  }
  let chain = focusedChain(from: focused)
  guard classify(chain) == .readable else {
    exit(protectedTargetExitCode)
  }
  writeSource(app, launched: launched, appElement: appElement)
  while let command = readLine() {
    if command == "read" {
      replyToRead(pid, launched: launched, chain: chain)
    } else {
      writeLine("unknown")
    }
  }
  exit(0)
}
