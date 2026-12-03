import AppKit
import Foundation

// The frontmost subcommand of the helper. `watch` prints one JSON line for the app in front when it starts, then one
// for each app the workspace activates ("frontmost"), launches ("launched") or sees quit ("terminated"), until its
// parent stops it or closes its stdin. It needs no Accessibility access. Each line has a "type" so readers skip the
// records they do not follow. A record names the app by process ID, bundle ID and name, never by path.

func runFrontmostCommand(_ arguments: [String]) -> Never {
  switch arguments.first ?? "" {
  case "watch": runFrontmostWatch()
  default: fail("Usage: macos-selected-text frontmost watch")
  }
}

func workspaceRecordLine(_ type: String, _ app: NSRunningApplication) -> Data? {
  var record: [String: Any] = ["type": type, "pid": Int(app.processIdentifier)]
  if let bundleID = app.bundleIdentifier { record["bundleId"] = bundleID }
  if let name = app.localizedName { record["name"] = name }
  guard var line = try? JSONSerialization.data(withJSONObject: record) else { return nil }
  line.append(0x0A)
  return line
}

func emitWorkspaceRecord(_ type: String, _ app: NSRunningApplication?) {
  guard let app, let line = workspaceRecordLine(type, app) else { return }
  FileHandle.standardOutput.write(line)
}

func observeWorkspace(_ name: Notification.Name, as type: String) {
  _ = NSWorkspace.shared.notificationCenter.addObserver(forName: name, object: nil, queue: .main) { note in
    emitWorkspaceRecord(type, note.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication)
  }
}

func exitWhenParentClosesStdin() {
  DispatchQueue.global(qos: .utility).async {
    _ = FileHandle.standardInput.readDataToEndOfFile()
    exit(0)
  }
}

func runFrontmostWatch() -> Never {
  signal(SIGPIPE, SIG_DFL)
  observeWorkspace(NSWorkspace.didActivateApplicationNotification, as: "frontmost")
  observeWorkspace(NSWorkspace.didLaunchApplicationNotification, as: "launched")
  observeWorkspace(NSWorkspace.didTerminateApplicationNotification, as: "terminated")
  emitWorkspaceRecord("frontmost", NSWorkspace.shared.frontmostApplication)
  exitWhenParentClosesStdin()
  RunLoop.main.run()
  exit(0)
}
