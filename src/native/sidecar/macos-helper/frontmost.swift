import AppKit
import Foundation

// The frontmost subcommand of the helper. `watch` prints one JSON line for the app in front when it starts, then one
// for each app the workspace activates, until its parent stops it or closes its stdin. It needs no Accessibility
// access. Each line has a "type" so later records (such as app launches) can share the stream.

func runFrontmostCommand(_ arguments: [String]) -> Never {
  switch arguments.first ?? "" {
  case "watch": runFrontmostWatch()
  default: fail("Usage: macos-selected-text frontmost watch")
  }
}

func frontmostRecordLine(_ app: NSRunningApplication) -> Data? {
  var record: [String: Any] = ["type": "frontmost", "pid": Int(app.processIdentifier)]
  if let bundleID = app.bundleIdentifier { record["bundleId"] = bundleID }
  if let name = app.localizedName { record["name"] = name }
  guard var line = try? JSONSerialization.data(withJSONObject: record) else { return nil }
  line.append(0x0A)
  return line
}

func emitFrontmostRecord(_ app: NSRunningApplication?) {
  guard let app, let line = frontmostRecordLine(app) else { return }
  FileHandle.standardOutput.write(line)
}

func exitWhenParentClosesStdin() {
  DispatchQueue.global(qos: .utility).async {
    _ = FileHandle.standardInput.readDataToEndOfFile()
    exit(0)
  }
}

func runFrontmostWatch() -> Never {
  signal(SIGPIPE, SIG_DFL)
  let center = NSWorkspace.shared.notificationCenter
  _ = center.addObserver(forName: NSWorkspace.didActivateApplicationNotification, object: nil, queue: .main) { note in
    emitFrontmostRecord(note.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication)
  }
  emitFrontmostRecord(NSWorkspace.shared.frontmostApplication)
  exitWhenParentClosesStdin()
  RunLoop.main.run()
  exit(0)
}
