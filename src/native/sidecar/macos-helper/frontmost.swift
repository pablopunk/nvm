import AppKit
import Foundation

// The frontmost subcommand of the helper. `watch` prints one JSON line for the app in front when it starts, then one
// for each app the workspace activates ("frontmost"), until its parent stops it or closes its stdin. It also follows
// the workspace's list of running apps, regular, background and menu-bar apps alike: the apps running when it starts
// are its baseline and are not reported, then each app that joins the list is "launched" and each that leaves it is
// "terminated". It needs no Accessibility access. Each line has a "type" so readers skip the records they do not
// follow. A record names the app by process ID, bundle ID, name and launch time ("launchedAtMs", which tells two
// processes that reused one ID apart), never by path.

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
  if let launched = app.launchDate { record["launchedAtMs"] = Int64(launched.timeIntervalSince1970 * 1000) }
  guard var line = try? JSONSerialization.data(withJSONObject: record) else { return nil }
  line.append(0x0A)
  return line
}

func emitWorkspaceRecord(_ type: String, _ app: NSRunningApplication?) {
  guard let app, let line = workspaceRecordLine(type, app) else { return }
  FileHandle.standardOutput.write(line)
}

// incarnationKey names one process of one app: its ID with its launch time and bundle ID, so a process that reuses an
// ID is a new app.
func incarnationKey(_ app: NSRunningApplication) -> String {
  let launched = app.launchDate.map { Int64($0.timeIntervalSince1970 * 1000) } ?? 0
  return "\(app.processIdentifier)|\(launched)|\(app.bundleIdentifier ?? "")"
}

// RunningAppsDiff reports the apps that joined or left the workspace's running list since the last look.
final class RunningAppsDiff {
  private var apps: [String: NSRunningApplication]
  private var observation: NSKeyValueObservation?

  init(_ baseline: [NSRunningApplication]) {
    apps = RunningAppsDiff.byIncarnation(baseline)
  }

  static func byIncarnation(_ list: [NSRunningApplication]) -> [String: NSRunningApplication] {
    Dictionary(list.map { (incarnationKey($0), $0) }, uniquingKeysWith: { first, _ in first })
  }

  func emitChanges(_ current: [NSRunningApplication]) {
    let now = RunningAppsDiff.byIncarnation(current)
    for (key, app) in apps where now[key] == nil { emitWorkspaceRecord("terminated", app) }
    for app in current where apps[incarnationKey(app)] == nil { emitWorkspaceRecord("launched", app) }
    apps = now
  }

  func follow(_ workspace: NSWorkspace) {
    observation = workspace.observe(\.runningApplications, options: [.new]) { [weak self] workspace, _ in
      let current = workspace.runningApplications
      DispatchQueue.main.async { self?.emitChanges(current) }
    }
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
  let workspace = NSWorkspace.shared
  _ = workspace.notificationCenter.addObserver(
    forName: NSWorkspace.didActivateApplicationNotification, object: nil, queue: .main
  ) { note in
    emitWorkspaceRecord("frontmost", note.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication)
  }
  emitWorkspaceRecord("frontmost", workspace.frontmostApplication)
  let running = RunningAppsDiff(workspace.runningApplications)
  running.follow(workspace)
  exitWhenParentClosesStdin()
  withExtendedLifetime(running) { RunLoop.main.run() }
  exit(0)
}
