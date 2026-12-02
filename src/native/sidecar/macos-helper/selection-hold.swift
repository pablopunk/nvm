import AppKit
import ApplicationServices
import Foundation

private let noFocusedElementExitCode: Int32 = 3
private let frontmostMismatchExitCode: Int32 = 4
private let protectedTargetExitCode: Int32 = 6
private let maxHeldSelectionBytes = 1_000_000
private let maxFocusedChainDepth = 8
private let heldMessagingTimeoutSeconds: Float = 0.5

/// The leaf text roles a hold accepts, each with the subroles it may report
/// besides none. Every other role, including containers such as web areas,
/// groups, scroll areas and documents, is refused, so a read never reaches
/// text outside the one field the user focused.
private let leafTextSubrolesByRole: [String: Set<String>] = [
  kAXTextFieldRole as String: [kAXSearchFieldSubrole as String],
  kAXTextAreaRole as String: [],
  kAXComboBoxRole as String: [],
]

/// Web content is not supported yet: a focused chain that passes through a
/// web area refuses, whatever leaf it ends at.
private let webAreaRole = "AXWebArea"

private enum HeldVerdict {
  case readable
  case protected
  case gone
  case denied
}

private enum AXAttributeRead {
  case value(AnyObject)
  case absent
  case failed(AXError)
}

private func verdictFor(_ error: AXError) -> HeldVerdict {
  switch error {
  case .invalidUIElement: return .gone
  case .apiDisabled: return .denied
  default: return .protected
  }
}

private func isAbsentAttribute(_ error: AXError) -> Bool {
  error == .noValue || error == .attributeUnsupported
    || error == .parameterizedAttributeUnsupported
}

private func readAttribute(_ element: AXUIElement, _ name: String) -> AXAttributeRead {
  var value: AnyObject?
  let result = AXUIElementCopyAttributeValue(element, name as CFString, &value)
  if result == .success, let value { return .value(value) }
  if result == .success || isAbsentAttribute(result) { return .absent }
  return .failed(result)
}

private func readParameterizedAttribute(
  _ element: AXUIElement,
  _ name: String,
  _ parameter: AnyObject
) -> AXAttributeRead {
  var value: AnyObject?
  let result = AXUIElementCopyParameterizedAttributeValue(
    element,
    name as CFString,
    parameter,
    &value
  )
  if result == .success, let value { return .value(value) }
  if result == .success || isAbsentAttribute(result) { return .absent }
  return .failed(result)
}

private func asElement(_ value: AnyObject) -> AXUIElement? {
  guard CFGetTypeID(value) == AXUIElementGetTypeID() else { return nil }
  return (value as! AXUIElement)
}

private enum FocusedChain {
  case chain([AXUIElement])
  case refused(HeldVerdict)
}

/// The focused chain from the app's focused element down to its deepest
/// focused descendant. A failed or unbounded descendant lookup is ambiguous,
/// so it refuses instead of stopping at a shallower element.
private func focusedChain(from root: AXUIElement) -> FocusedChain {
  var chain = [root]
  for _ in 0..<maxFocusedChainDepth {
    guard let current = chain.last else { return .refused(.gone) }
    switch readAttribute(current, kAXFocusedUIElementAttribute as String) {
    case .absent:
      return .chain(chain)
    case .failed(let error):
      return .refused(verdictFor(error))
    case .value(let value):
      guard let next = asElement(value) else { return .refused(.protected) }
      if CFEqual(next, current) { return .chain(chain) }
      chain.append(next)
    }
  }
  return .refused(.protected)
}

private let secureTextFieldSubrole = kAXSecureTextFieldSubrole as String

private enum RoleRead {
  case role(String)
  case refused(HeldVerdict)
}

private func roleOf(_ element: AXUIElement) -> RoleRead {
  switch readAttribute(element, kAXRoleAttribute as String) {
  case .absent: return .refused(.protected)
  case .failed(let error): return .refused(verdictFor(error))
  case .value(let roleValue):
    guard let role = roleValue as? String else { return .refused(.protected) }
    return .role(role)
  }
}

/// A leaf is readable only when its role is on the leaf text allowlist and
/// its subrole is none or one that role allows; a secure field never is.
private func classifyLeaf(_ leaf: AXUIElement) -> HeldVerdict {
  let allowedSubroles: Set<String>
  switch roleOf(leaf) {
  case .refused(let verdict): return verdict
  case .role(let role):
    guard role != secureTextFieldSubrole, let subroles = leafTextSubrolesByRole[role] else {
      return .protected
    }
    allowedSubroles = subroles
  }
  switch readAttribute(leaf, kAXSubroleAttribute as String) {
  case .failed(let error): return verdictFor(error)
  case .absent: return .readable
  case .value(let subroleValue):
    guard let subrole = subroleValue as? String, subrole != secureTextFieldSubrole else {
      return .protected
    }
    return allowedSubroles.contains(subrole) ? .readable : .protected
  }
}

/// The focused chain refuses when any element in it is a web area or has a
/// role it cannot read, so web content is never held.
private func classifyAncestors(_ chain: [AXUIElement]) -> HeldVerdict {
  for element in chain.dropLast() {
    switch roleOf(element) {
    case .refused(let verdict): return verdict
    case .role(let role):
      if role == webAreaRole { return .protected }
    }
  }
  return .readable
}

private enum HeldText {
  case text(String)
  case empty
  case refused(HeldVerdict)
}

private func textOf(_ value: AnyObject) -> String? {
  if let value = value as? String { return value }
  if let value = value as? NSAttributedString { return value.string }
  return nil
}

private func heldText(from read: AXAttributeRead) -> HeldText? {
  switch read {
  case .absent: return nil
  case .failed(let error): return .refused(verdictFor(error))
  case .value(let value):
    guard let text = textOf(value) else { return .refused(.protected) }
    return text.isEmpty ? nil : .text(text)
  }
}

private func heldTextFromSelectedMarkerRange(_ element: AXUIElement) -> HeldText? {
  switch readAttribute(element, "AXSelectedTextMarkerRange") {
  case .absent: return nil
  case .failed(let error): return .refused(verdictFor(error))
  case .value(let markerRange):
    for name in ["AXStringForTextMarkerRange", "AXAttributedStringForTextMarkerRange"] {
      if let outcome = heldText(from: readParameterizedAttribute(element, name, markerRange)) {
        return outcome
      }
    }
    return nil
  }
}

private func heldTextFromSelectedRange(_ element: AXUIElement) -> HeldText? {
  switch readAttribute(element, kAXSelectedTextRangeAttribute as String) {
  case .absent: return nil
  case .failed(let error): return .refused(verdictFor(error))
  case .value(let rangeValue):
    var range = CFRange(location: 0, length: 0)
    guard
      CFGetTypeID(rangeValue) == AXValueGetTypeID(),
      AXValueGetValue(rangeValue as! AXValue, .cfRange, &range)
    else {
      return .refused(.protected)
    }
    if range.length <= 0 { return HeldText.empty }
    for name in [
      kAXStringForRangeParameterizedAttribute as String,
      kAXAttributedStringForRangeParameterizedAttribute as String,
    ] {
      if let outcome = heldText(from: readParameterizedAttribute(element, name, rangeValue)) {
        return outcome
      }
    }
    return nil
  }
}

/// Reads only the selection: the selected text, the selected marker range or
/// the selected character range. It never reads the element's whole value,
/// and any accessibility failure refuses instead of trying the next source.
private func selectedTextOfHeld(_ leaf: AXUIElement) -> HeldText {
  if let outcome = heldText(from: readAttribute(leaf, kAXSelectedTextAttribute as String)) {
    return outcome
  }
  if let outcome = heldTextFromSelectedMarkerRange(leaf) { return outcome }
  if let outcome = heldTextFromSelectedRange(leaf) { return outcome }
  return HeldText.empty
}

private func owningWindowTitle(of element: AXUIElement) -> String {
  guard
    case .value(let windowValue) = readAttribute(element, kAXWindowAttribute as String),
    let window = asElement(windowValue),
    case .value(let titleValue) = readAttribute(window, kAXTitleAttribute as String)
  else {
    return ""
  }
  return titleValue as? String ?? ""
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

private func replyWord(for verdict: HeldVerdict) -> String {
  switch verdict {
  case .readable: return "none"
  case .protected: return "protected"
  case .gone: return "gone"
  case .denied: return "denied"
  }
}

private func writeSource(
  _ app: NSRunningApplication,
  launched: Date,
  leaf: AXUIElement
) {
  let source: [String: Any] = [
    "pid": Int(app.processIdentifier),
    "launched": String(launched.timeIntervalSince1970),
    "bundle": app.bundleIdentifier ?? "",
    "name": app.localizedName ?? "",
    "window": owningWindowTitle(of: leaf),
  ]
  guard
    let data = try? JSONSerialization.data(withJSONObject: source),
    let line = String(data: data, encoding: .utf8)
  else {
    fail("Could not describe the held app")
  }
  writeLine(line)
}

private func writeHeldText(_ text: String) {
  let bounded = String(
    decoding: text.utf8.prefix(maxHeldSelectionBytes),
    as: UTF8.self
  )
  let data = Data(bounded.utf8)
  writeLine("text \(data.count)")
  FileHandle.standardOutput.write(data)
}

/// Checks the app instance and the held leaf, reads the selection, then
/// checks both again so no bytes leave for an element that changed meanwhile.
/// It reads the held leaf alone and never looks for a focused descendant.
private func replyToRead(_ pid: pid_t, launched: Date, leaf: AXUIElement) {
  func currentVerdict() -> HeldVerdict {
    isSameInstance(pid, launched: launched) ? classifyLeaf(leaf) : .gone
  }
  let before = currentVerdict()
  guard before == .readable else {
    writeLine(replyWord(for: before))
    return
  }
  let outcome = selectedTextOfHeld(leaf)
  let after = currentVerdict()
  guard after == .readable else {
    writeLine(replyWord(for: after))
    return
  }
  switch outcome {
  case .refused(let verdict): writeLine(replyWord(for: verdict == .readable ? .protected : verdict))
  case .empty: writeLine("none")
  case .text(let text): writeHeldText(text)
  }
}

private func expectedFrontmost(_ arguments: [String]) -> (pid: pid_t, bundle: String)? {
  guard arguments.count == 2, let pid = pid_t(arguments[0]), pid > 0, !arguments[1].isEmpty
  else {
    return nil
  }
  return (pid: pid, bundle: arguments[1])
}

private func exitForRefusal(_ verdict: HeldVerdict) -> Never {
  switch verdict {
  case .denied: fail("Accessibility access is blocked", code: 2)
  case .gone: exit(noFocusedElementExitCode)
  default: exit(protectedTargetExitCode)
  }
}

/// Holds the focused leaf text field of the app the palette was summoned over, named
/// by its PID and bundle, for as long as stdin stays open. A different app in
/// front refuses. It prints who it holds, never what the element holds, then
/// answers each "read" line from that element alone.
func holdFocusedSelection(_ arguments: [String]) -> Never {
  guard let expected = expectedFrontmost(arguments) else {
    fail("Usage: macos-selected-text selection-hold <pid> <bundle>")
  }
  let pid = expected.pid
  let bundle = expected.bundle
  guard
    let app = NSWorkspace.shared.frontmostApplication,
    app.processIdentifier == pid,
    app.bundleIdentifier == bundle
  else {
    exit(frontmostMismatchExitCode)
  }
  guard let launched = app.launchDate else { exit(noFocusedElementExitCode) }
  AXUIElementSetMessagingTimeout(AXUIElementCreateSystemWide(), heldMessagingTimeoutSeconds)
  let appElement = AXUIElementCreateApplication(pid)
  AXUIElementSetMessagingTimeout(appElement, heldMessagingTimeoutSeconds)
  AXUIElementSetAttributeValue(
    appElement,
    "AXManualAccessibility" as CFString,
    kCFBooleanTrue
  )
  let focused: AXUIElement
  switch readAttribute(appElement, kAXFocusedUIElementAttribute as String) {
  case .absent: exit(noFocusedElementExitCode)
  case .failed(let error): exitForRefusal(verdictFor(error))
  case .value(let value):
    guard let element = asElement(value) else { exit(protectedTargetExitCode) }
    focused = element
  }
  let chain: [AXUIElement]
  switch focusedChain(from: focused) {
  case .refused(let verdict): exitForRefusal(verdict)
  case .chain(let held): chain = held
  }
  for element in chain {
    AXUIElementSetMessagingTimeout(element, heldMessagingTimeoutSeconds)
  }
  guard let leaf = chain.last else { exit(noFocusedElementExitCode) }
  let ancestors = classifyAncestors(chain)
  guard ancestors == .readable else { exitForRefusal(ancestors) }
  let verdict = classifyLeaf(leaf)
  guard verdict == .readable else { exitForRefusal(verdict) }
  guard isSameInstance(pid, launched: launched) else { exit(frontmostMismatchExitCode) }
  writeSource(app, launched: launched, leaf: leaf)
  while let command = readLine() {
    if command == "read" {
      replyToRead(pid, launched: launched, leaf: leaf)
    } else {
      writeLine("unknown")
    }
  }
  exit(0)
}
