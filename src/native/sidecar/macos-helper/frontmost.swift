import AppKit
import Foundation

// The frontmost subcommand of the helper. `watch` prints one JSON line for the app in front when it starts, then one
// for each app the workspace activates ("frontmost"), until its parent stops it or closes its stdin. It also follows
// the workspace's list of running apps, regular, background and menu-bar apps alike: the apps running when it starts
// are its baseline and are not reported, then each app that leaves the list is "terminated" and each that joins it is
// "launched". It needs no Accessibility access. Each line has a "type" so readers skip the records they do not follow.
// A lifecycle record names the app by process ID, bundle ID, name and "incarnation", a number the helper gives each
// running app the first time it sees it, so two processes that reused one ID differ. No record carries a path.

func runFrontmostCommand(_ arguments: [String]) -> Never {
  switch arguments.first ?? "" {
  case "watch": runFrontmostWatch()
  default: fail("Usage: macos-selected-text frontmost watch")
  }
}

func workspaceRecordLine(_ type: String, _ app: NSRunningApplication, incarnation: UInt64? = nil) -> Data? {
  var record: [String: Any] = ["type": type, "pid": Int(app.processIdentifier)]
  if let bundleID = app.bundleIdentifier { record["bundleId"] = bundleID }
  if let name = app.localizedName { record["name"] = name }
  if let incarnation { record["incarnation"] = incarnation }
  guard var line = try? JSONSerialization.data(withJSONObject: record) else { return nil }
  line.append(0x0A)
  return line
}

func emitWorkspaceRecord(_ type: String, _ app: NSRunningApplication?, incarnation: UInt64? = nil) {
  guard let app, let line = workspaceRecordLine(type, app, incarnation: incarnation) else { return }
  FileHandle.standardOutput.write(line)
}

// SeenApp is a running app the helper has seen, with the incarnation it gave it.
struct SeenApp {
  let app: NSRunningApplication
  let incarnation: UInt64
}

// RunningAppsDiff reports the apps that joined or left the workspace's running list since the last look. An app is
// one NSRunningApplication instance, held while it runs, so its identity never stands for another process. Within one
// look, quits come before launches, each in process ID then incarnation order.
final class RunningAppsDiff {
  private var seen: [ObjectIdentifier: SeenApp] = [:]
  private var nextIncarnation: UInt64 = 0
  private var observation: NSKeyValueObservation?

  init(_ baseline: [NSRunningApplication]) {
    for app in baseline { _ = sight(app) }
  }

  private func sight(_ app: NSRunningApplication) -> SeenApp {
    if let known = seen[ObjectIdentifier(app)] { return known }
    nextIncarnation += 1
    let fresh = SeenApp(app: app, incarnation: nextIncarnation)
    seen[ObjectIdentifier(app)] = fresh
    return fresh
  }

  static func ordered(_ apps: [SeenApp]) -> [SeenApp] {
    apps.sorted { ($0.app.processIdentifier, $0.incarnation) < ($1.app.processIdentifier, $1.incarnation) }
  }

  func emitChanges(_ current: [NSRunningApplication]) {
    let currentIDs = Set(current.map { ObjectIdentifier($0) })
    let gone = seen.filter { !currentIDs.contains($0.key) }
    for (id, _) in gone { seen.removeValue(forKey: id) }
    let joined = current.filter { seen[ObjectIdentifier($0)] == nil }.map { sight($0) }
    for left in RunningAppsDiff.ordered(Array(gone.values)) {
      emitWorkspaceRecord("terminated", left.app, incarnation: left.incarnation)
    }
    for arrived in RunningAppsDiff.ordered(joined) {
      emitWorkspaceRecord("launched", arrived.app, incarnation: arrived.incarnation)
    }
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
