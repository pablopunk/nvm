import AppKit
import EventKit
import Foundation

// The calendar subcommand of the helper. `access` prints allowed, denied or not-determined. `request-access` asks the
// user when they have not decided, waits for the answer and prints the state. `events <from> <to>` prints, as one JSON
// array, the events of every calendar that overlap the two Unix times, by start; it never asks, and exits 2 when access
// is denied and 3 when the user has not decided.

func runCalendarCommand(_ arguments: [String]) -> Never {
  let store = EKEventStore()
  switch arguments.first ?? "" {
  case "access":
    print(calendarState())
    exit(0)
  case "request-access":
    if calendarState() == "not-determined" { _ = requestCalendarAccess(store) }
    print(calendarState())
    exit(0)
  case "events":
    break
  default:
    fail("Usage: macos-selected-text calendar <access|request-access|events <from-unix> <to-unix>>")
  }
  guard arguments.count == 3, let from = Double(arguments[1]), let to = Double(arguments[2]), from < to else {
    fail("Usage: macos-selected-text calendar events <from-unix> <to-unix>")
  }
  switch calendarState() {
  case "allowed": break
  case "not-determined": fail("Calendars access is not decided", code: 3)
  default: fail("Nevermind does not have Calendars access", code: 2)
  }
  let predicate = store.predicateForEvents(
    withStart: Date(timeIntervalSince1970: from), end: Date(timeIntervalSince1970: to), calendars: nil)
  let events = store.events(matching: predicate).sorted { $0.startDate < $1.startDate }
  var records: [[String: Any]] = []
  for event in events.prefix(50) {
    var record: [String: Any] = [
      "id": event.eventIdentifier ?? "",
      "title": event.title ?? "",
      "calendar": event.calendar?.title ?? "",
      "start": event.startDate.timeIntervalSince1970,
      "end": event.endDate.timeIntervalSince1970,
      "allDay": event.isAllDay,
    ]
    if let color = event.calendar?.color?.usingColorSpace(.sRGB) {
      record["color"] = String(
        format: "#%02x%02x%02x", Int(color.redComponent * 255), Int(color.greenComponent * 255),
        Int(color.blueComponent * 255))
    }
    records.append(record)
  }
  guard let data = try? JSONSerialization.data(withJSONObject: records) else {
    fail("Could not encode the events")
  }
  FileHandle.standardOutput.write(data)
  exit(0)
}

// calendarState is the Calendars permission as allowed, denied or not-determined. Write-only access cannot read events,
// so it is denied here.
func calendarState() -> String {
  let status = EKEventStore.authorizationStatus(for: .event)
  if status == .notDetermined { return "not-determined" }
  if #available(macOS 14.0, *) {
    return status == .fullAccess ? "allowed" : "denied"
  }
  return status == .authorized ? "allowed" : "denied"
}

// requestCalendarAccess asks the user for full access to events and waits for the answer.
func requestCalendarAccess(_ store: EKEventStore) -> Bool {
  let answered = DispatchSemaphore(value: 0)
  var granted = false
  if #available(macOS 14.0, *) {
    store.requestFullAccessToEvents { ok, _ in
      granted = ok
      answered.signal()
    }
  } else {
    store.requestAccess(to: .event) { ok, _ in
      granted = ok
      answered.signal()
    }
  }
  answered.wait()
  return granted
}
