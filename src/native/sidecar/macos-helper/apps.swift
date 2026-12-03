import AppKit
import Foundation

// The apps subcommand of the helper. It needs no Accessibility access.
//   apps instances <bundle path>   prints a JSON list of the bundle's running instances: pid, executable, started.
//   apps force-quit <pid> <executable> <started>   force terminates the NSRunningApplication whose pid, executable
//   and launch time all match, and exits 3 when no instance matches, so a reused pid is never ended.

func runAppsCommand(_ arguments: [String]) -> Never {
  switch arguments.first ?? "" {
  case "instances" where arguments.count == 2: printAppInstances(bundlePath: arguments[1])
  case "force-quit" where arguments.count == 4: forceQuitAppInstance(arguments[1], arguments[2], arguments[3])
  default: fail("Usage: macos-selected-text apps instances <bundle> | apps force-quit <pid> <executable> <started>")
  }
}

// isNevermindProcess is true for this helper and for the app that started it, which a force quit never ends.
func isNevermindProcess(_ pid: pid_t) -> Bool {
  pid == getpid() || pid == getppid()
}

func appInstanceExecutable(_ app: NSRunningApplication) -> String? {
  app.executableURL?.resolvingSymlinksInPath().path
}

func appInstanceStarted(_ app: NSRunningApplication) -> String? {
  guard let launched = app.launchDate else { return nil }
  return String(Int64((launched.timeIntervalSince1970 * 1000).rounded()))
}

func printAppInstances(bundlePath: String) -> Never {
  let wanted = URL(fileURLWithPath: bundlePath).standardizedFileURL.resolvingSymlinksInPath().path.lowercased()
  var records: [[String: Any]] = []
  for app in NSWorkspace.shared.runningApplications where !isNevermindProcess(app.processIdentifier) {
    guard
      let bundle = app.bundleURL?.standardizedFileURL.resolvingSymlinksInPath().path.lowercased(), bundle == wanted,
      let executable = appInstanceExecutable(app), let started = appInstanceStarted(app)
    else { continue }
    records.append(["pid": Int(app.processIdentifier), "executable": executable, "started": started])
  }
  guard let data = try? JSONSerialization.data(withJSONObject: records) else { fail("cannot encode the apps") }
  FileHandle.standardOutput.write(data)
  exit(0)
}

func forceQuitAppInstance(_ pidText: String, _ executable: String, _ started: String) -> Never {
  guard
    let pid = pid_t(pidText), pid > 1, !isNevermindProcess(pid),
    let app = NSRunningApplication(processIdentifier: pid), !app.isTerminated,
    appInstanceExecutable(app) == executable, appInstanceStarted(app) == started
  else { fail("the app is not running as it was", code: 3) }
  guard app.forceTerminate() else { fail("the app could not be force quit") }
  exit(0)
}
