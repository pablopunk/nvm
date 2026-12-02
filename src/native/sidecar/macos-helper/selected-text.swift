import AppKit
import ApplicationServices
import Foundation

private let noSelectionExitCode: Int32 = 3
private let protectedFieldExitCode: Int32 = 6
private let windowChangedExitCode: Int32 = 7
private let unverifiedFocusExitCode: Int32 = 8

func fail(_ message: String, code: Int32 = 1) -> Never {
  FileHandle.standardError.write(Data("\(message)\n".utf8))
  exit(code)
}

func attribute(_ element: AXUIElement, _ name: CFString) -> AnyObject? {
  var value: AnyObject?
  let result = AXUIElementCopyAttributeValue(element, name, &value)
  guard result != .apiDisabled else {
    fail("Accessibility access is blocked", code: 2)
  }
  guard result == .success else {
    return nil
  }
  return value
}

private func parameterizedAttribute(
  _ element: AXUIElement,
  _ name: CFString,
  _ parameter: AnyObject
) -> AnyObject? {
  var value: AnyObject?
  let result = AXUIElementCopyParameterizedAttributeValue(
    element,
    name,
    parameter,
    &value
  )
  guard result != .apiDisabled else {
    fail("Accessibility access is blocked", code: 2)
  }
  guard result == .success else {
    return nil
  }
  return value
}

private func text(_ value: AnyObject?) -> String? {
  if let value = value as? String, !value.isEmpty { return value }
  if let value = value as? NSAttributedString, !value.string.isEmpty {
    return value.string
  }
  return nil
}

private func element(_ value: AnyObject?) -> AXUIElement? {
  guard let value, CFGetTypeID(value) == AXUIElementGetTypeID() else {
    return nil
  }
  return (value as! AXUIElement)
}

private func selectedRange(_ element: AXUIElement) -> (AnyObject, CFRange)? {
  guard
    let value = attribute(element, kAXSelectedTextRangeAttribute as CFString)
  else {
    return nil
  }
  var range = CFRange(location: 0, length: 0)
  guard
    CFGetTypeID(value) == AXValueGetTypeID(),
    AXValueGetValue(value as! AXValue, .cfRange, &range),
    range.length > 0
  else {
    return nil
  }
  return (value, range)
}

private func selectedTextFromRange(
  _ element: AXUIElement,
  _ rangeValue: AnyObject,
  _ range: CFRange
) -> String? {
  for name in [
    kAXStringForRangeParameterizedAttribute as CFString,
    kAXAttributedStringForRangeParameterizedAttribute as CFString,
  ] {
    if let result = text(parameterizedAttribute(element, name, rangeValue)) {
      return result
    }
  }

  guard let fullText = attribute(element, kAXValueAttribute as CFString) as? String
  else {
    return nil
  }
  let utf16 = fullText.utf16
  guard
    let start = utf16.index(
      utf16.startIndex,
      offsetBy: range.location,
      limitedBy: utf16.endIndex
    ),
    let end = utf16.index(
      start,
      offsetBy: range.length,
      limitedBy: utf16.endIndex
    )
  else {
    return nil
  }
  return String(utf16[start..<end])
}

private func isSecureField(_ element: AXUIElement) -> Bool {
  let role = attribute(element, kAXRoleAttribute as CFString) as? String
  let subrole = attribute(element, kAXSubroleAttribute as CFString) as? String
  return role == "AXSecureTextField" || subrole == (kAXSecureTextFieldSubrole as String)
}

/// The focused element of the app, or any element it delegates focus to, is
/// a password field: its text is never read and no copy is sent to it.
private func focusedHierarchyIsSecure(_ app: AXUIElement) -> Bool {
  guard var current = element(attribute(app, kAXFocusedUIElementAttribute as CFString)) else {
    return false
  }
  for _ in 0..<8 {
    if isSecureField(current) { return true }
    guard let focused = element(
      attribute(current, kAXFocusedUIElementAttribute as CFString)
    ) else {
      return false
    }
    current = focused
  }
  return false
}

private func refuseSecureField(_ app: AXUIElement) {
  if focusedHierarchyIsSecure(app) {
    fail("The focused field is a password field", code: protectedFieldExitCode)
  }
}

func selectedText(_ element: AXUIElement) -> String? {
  if isSecureField(element) {
    return nil
  }

  if let result = text(attribute(element, kAXSelectedTextAttribute as CFString)) {
    return result
  }
  if let markerRange = attribute(element, "AXSelectedTextMarkerRange" as CFString) {
    for name in [
      "AXStringForTextMarkerRange" as CFString,
      "AXAttributedStringForTextMarkerRange" as CFString,
    ] {
      if let result = text(parameterizedAttribute(element, name, markerRange)) {
        return result
      }
    }
  }
  if let (rangeValue, range) = selectedRange(element) {
    return selectedTextFromRange(element, rangeValue, range)
  }
  return nil
}

private func selectedTextFromFocusedHierarchy(_ root: AXUIElement) -> String? {
  var current = root
  for _ in 0..<8 {
    if let result = selectedText(current) { return result }
    guard let focused = element(
      attribute(current, kAXFocusedUIElementAttribute as CFString)
    ) else {
      return nil
    }
    current = focused
  }
  return nil
}

private func textValue(_ element: AXUIElement) -> String? {
  attribute(element, kAXValueAttribute as CFString) as? String
}

private func replacementApplied(
  _ element: AXUIElement,
  _ replacement: String,
  _ valueBefore: String?
) -> Bool {
  for attempt in 0..<8 {
    if attempt > 0 { Thread.sleep(forTimeInterval: 0.04) }
    guard let valueAfter = textValue(element) else { return false }
    if valueAfter == valueBefore { continue }
    return valueAfter.contains(replacement)
  }
  return false
}

private func replaceSelectedTextInFocusedHierarchy(
  _ root: AXUIElement,
  _ replacement: String
) -> Bool {
  var current = root
  for _ in 0..<8 {
    if selectedText(current) != nil {
      var settable = DarwinBoolean(false)
      if
        AXUIElementIsAttributeSettable(
          current,
          kAXSelectedTextAttribute as CFString,
          &settable
        ) == .success,
        settable.boolValue
      {
        let valueBefore = textValue(current)
        if
          AXUIElementSetAttributeValue(
            current,
            kAXSelectedTextAttribute as CFString,
            replacement as CFTypeRef
          ) == .success
        {
          return replacementApplied(current, replacement, valueBefore)
        }
      }
    }
    guard let focused = element(
      attribute(current, kAXFocusedUIElementAttribute as CFString)
    ) else {
      return false
    }
    current = focused
  }
  return false
}

func readSelection(pid: pid_t) -> Never {
  let app = AXUIElementCreateApplication(pid)
  AXUIElementSetAttributeValue(
    app,
    "AXManualAccessibility" as CFString,
    kCFBooleanTrue
  )

  refuseSecureField(app)
  for attempt in 0..<2 {
    if
      NSWorkspace.shared.frontmostApplication?.processIdentifier == pid,
      let focused = element(
        attribute(app, kAXFocusedUIElementAttribute as CFString)
      ), let result = selectedTextFromFocusedHierarchy(focused)
    {
      FileHandle.standardOutput.write(Data(result.utf8))
      exit(0)
    }
    if attempt == 0 { Thread.sleep(forTimeInterval: 0.06) }
  }
  guard NSWorkspace.shared.frontmostApplication?.processIdentifier == pid else {
    fail("Selection target is not frontmost", code: 4)
  }
  exit(noSelectionExitCode)
}

private let copyModifiers: CGEventFlags = [
  .maskCommand, .maskControl, .maskAlternate, .maskShift,
]

/// A global shortcut's modifiers are still down when its handler runs; a copy
/// sent with them is Command+Control+Alt+C, not Command+C. Wait for the user to
/// let go, bounded, and report 5 if they never do.
private func waitForModifiersReleased() -> Bool {
  let deadline = Date().addingTimeInterval(1.5)
  while !CGEventSource.flagsState(.combinedSessionState)
    .intersection(copyModifiers).isEmpty
  {
    if Date() >= deadline { return false }
    Thread.sleep(forTimeInterval: 0.02)
  }
  return true
}

func copySelection(pid: pid_t) -> Never {
  guard CGPreflightPostEventAccess() else {
    fail("Accessibility access for keyboard events is blocked", code: 2)
  }
  guard NSWorkspace.shared.frontmostApplication?.processIdentifier == pid else {
    fail("Selection target is not frontmost", code: 4)
  }
  guard waitForModifiersReleased() else {
    fail("Shortcut modifier keys are still held", code: 5)
  }
  refuseSecureField(AXUIElementCreateApplication(pid))
  postCopyShortcut()
}

/// Posts Command+C, to the one process pid when it is given and to the
/// focused app otherwise.
private func postCopyShortcut(toPid pid: pid_t? = nil) -> Never {
  guard let source = CGEventSource(stateID: .hidSystemState) else {
    fail("Could not create keyboard event source")
  }
  for keyDown in [true, false] {
    guard
      let event = CGEvent(
        keyboardEventSource: source,
        virtualKey: 8,
        keyDown: keyDown
      )
    else {
      fail("Could not create keyboard event")
    }
    event.flags = .maskCommand
    if let pid {
      event.postToPid(pid)
    } else {
      event.post(tap: .cghidEventTap)
    }
  }
  exit(0)
}

func replaceSelection(pid: pid_t) -> Never {
  guard NSWorkspace.shared.frontmostApplication?.processIdentifier == pid else {
    fail("Selection target is not frontmost", code: 4)
  }
  let data = FileHandle.standardInput.readDataToEndOfFile()
  guard let replacement = String(data: data, encoding: .utf8) else {
    fail("Replacement text is not valid UTF-8")
  }
  let app = AXUIElementCreateApplication(pid)
  AXUIElementSetAttributeValue(
    app,
    "AXManualAccessibility" as CFString,
    kCFBooleanTrue
  )
  guard let focused = element(
    attribute(app, kAXFocusedUIElementAttribute as CFString)
  ), replaceSelectedTextInFocusedHierarchy(focused, replacement) else {
    exit(noSelectionExitCode)
  }
  exit(0)
}

/// The app's focused window when the window helper can name it.
private func focusedWindow(_ app: AXUIElement, pid: pid_t) -> AccessibleWindow? {
  guard let window = element(attribute(app, kAXFocusedWindowAttribute as CFString)) else {
    return nil
  }
  return accessibleWindow(window, pid: pid)
}

/// Refuses unless the approved app is in front with the approved window
/// focused, and returns that window. The caller checks it immediately before
/// it acts.
@discardableResult
private func requireApprovedTarget(_ app: AXUIElement, pid: pid_t, windowKey: String) -> AXUIElement {
  guard NSWorkspace.shared.frontmostApplication?.processIdentifier == pid else {
    fail("Selection target is not frontmost", code: 4)
  }
  guard let window = focusedWindow(app, pid: pid), window.key == windowKey else {
    fail("The approved window is not focused", code: windowChangedExitCode)
  }
  return window.element
}

/// The value of an attribute that must answer. An element that reports it has
/// no such attribute or no value answers nil; any other Accessibility error
/// refuses, as a focus that cannot be checked is never treated as safe.
private func checkedAttribute(_ element: AXUIElement, _ name: CFString) -> AnyObject? {
  var value: AnyObject?
  switch AXUIElementCopyAttributeValue(element, name, &value) {
  case .success:
    return value
  case .noValue, .attributeUnsupported:
    return nil
  case .apiDisabled:
    fail("Accessibility access is blocked", code: 2)
  default:
    fail("The focused element could not be checked", code: unverifiedFocusExitCode)
  }
}

/// A role or subrole that names a secure field, including the ones apps
/// report under their own names, such as a secure search field.
private func namesSecureField(_ value: String?) -> Bool {
  guard let value else { return false }
  return value == (kAXSecureTextFieldSubrole as String) || value.localizedCaseInsensitiveContains("secure")
}

private let copySafeRoles: Set<String> = [
  kAXTextFieldRole as String,
  kAXTextAreaRole as String,
  kAXComboBoxRole as String,
  "AXWebArea",
]

private let copySafeSubroles: Set<String> = ["AXSearchField"]

/// One focused element's role and subrole, read fail closed: a missing role,
/// a role that is not a string or a secure role or subrole refuses.
private func requireCheckedRole(_ current: AXUIElement) -> (role: String, subrole: String?) {
  guard let role = checkedAttribute(current, kAXRoleAttribute as CFString) as? String else {
    fail("The focused element reports no role", code: unverifiedFocusExitCode)
  }
  let subroleValue = checkedAttribute(current, kAXSubroleAttribute as CFString)
  let subrole = subroleValue as? String
  guard subroleValue == nil || subrole != nil else {
    fail("The focused element reports an unreadable subrole", code: unverifiedFocusExitCode)
  }
  if namesSecureField(role) || namesSecureField(subrole) {
    fail("The focused field is a password field", code: protectedFieldExitCode)
  }
  return (role, subrole)
}

/// The element that finally holds focus, after every element the app
/// delegates focus to has been checked: none may be a secure field, and any
/// Accessibility error on the way refuses.
private func requireCheckedFocus(_ app: AXUIElement) -> (element: AXUIElement, role: String, subrole: String?) {
  guard var current = element(checkedAttribute(app, kAXFocusedUIElementAttribute as CFString)) else {
    fail("No focused element to check", code: unverifiedFocusExitCode)
  }
  for _ in 0..<8 {
    let (role, subrole) = requireCheckedRole(current)
    guard let focused = element(checkedAttribute(current, kAXFocusedUIElementAttribute as CFString)),
      !CFEqual(focused, current)
    else {
      return (current, role, subrole)
    }
    current = focused
  }
  fail("The focused element is nested too deep to check", code: unverifiedFocusExitCode)
}

/// Refuses unless the focused element is a known kind of plain text input:
/// a text field, text area, combo box or web area, with no subrole or a known
/// safe one. Returns that element.
private func requireCopySafeFocus(_ app: AXUIElement) -> AXUIElement {
  let focus = requireCheckedFocus(app)
  guard copySafeRoles.contains(focus.role),
    focus.subrole.map(copySafeSubroles.contains) ?? true
  else {
    fail("The focused element is not a known text input: \(focus.role)", code: unverifiedFocusExitCode)
  }
  return focus.element
}

/// The window an element belongs to, or nil when it does not say.
private func windowOf(_ focused: AXUIElement) -> AXUIElement? {
  element(checkedAttribute(focused, kAXWindowAttribute as CFString))
    ?? element(checkedAttribute(focused, kAXTopLevelUIElementAttribute as CFString))
}

/// Refuses unless focused belongs to window.
private func requireInWindow(_ focused: AXUIElement, _ window: AXUIElement) {
  guard let owner = windowOf(focused), CFEqual(owner, window) else {
    fail("The focused element is not in the approved window", code: windowChangedExitCode)
  }
}

func readSelectionGuarded(pid: pid_t, windowKey: String) -> Never {
  let app = AXUIElementCreateApplication(pid)
  AXUIElementSetAttributeValue(
    app,
    "AXManualAccessibility" as CFString,
    kCFBooleanTrue
  )
  let window = requireApprovedTarget(app, pid: pid, windowKey: windowKey)
  let focused = requireCheckedFocus(app).element
  requireInWindow(focused, window)
  guard let result = selectedTextFromFocusedHierarchy(focused) else {
    exit(noSelectionExitCode)
  }
  requireApprovedTarget(app, pid: pid, windowKey: windowKey)
  FileHandle.standardOutput.write(Data(result.utf8))
  exit(0)
}

func copySelectionGuarded(pid: pid_t, windowKey: String) -> Never {
  guard CGPreflightPostEventAccess() else {
    fail("Accessibility access for keyboard events is blocked", code: 2)
  }
  guard waitForModifiersReleased() else {
    fail("Shortcut modifier keys are still held", code: 5)
  }
  let app = AXUIElementCreateApplication(pid)
  let window = requireApprovedTarget(app, pid: pid, windowKey: windowKey)
  let focused = requireCopySafeFocus(app)
  requireInWindow(focused, window)
  requireUnchangedTarget(app, pid: pid, windowKey: windowKey, focused: focused)
  postCopyShortcut(toPid: pid)
}

/// The last check before the copy is posted: the approved app is still in
/// front, its approved window is still focused and the checked element still
/// holds focus.
private func requireUnchangedTarget(_ app: AXUIElement, pid: pid_t, windowKey: String, focused: AXUIElement) {
  requireApprovedTarget(app, pid: pid, windowKey: windowKey)
  guard
    let now = element(checkedAttribute(app, kAXFocusedUIElementAttribute as CFString)),
    CFEqual(now, focused) || focusDelegates(from: now, to: focused)
  else {
    fail("The focused element changed", code: windowChangedExitCode)
  }
}

/// Whether focus delegated from start reaches target.
private func focusDelegates(from start: AXUIElement, to target: AXUIElement) -> Bool {
  var current = start
  for _ in 0..<8 {
    guard let next = element(checkedAttribute(current, kAXFocusedUIElementAttribute as CFString)),
      !CFEqual(next, current)
    else {
      return false
    }
    if CFEqual(next, target) { return true }
    current = next
  }
  return false
}
