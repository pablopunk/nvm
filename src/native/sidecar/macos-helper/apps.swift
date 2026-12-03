import AppKit
import Foundation

// The apps subcommand of the helper. It needs no Accessibility access.
//   apps running   prints a JSON list of every running app instance that has a bundle identifier: pid, executable,
//   started, its bundle (app) and bundle identifier (bundleId).
//   apps force-quit <pid> <executable> <started> <bundle> <bundleId> <bundleFile>   force terminates the
//   NSRunningApplication whose pid, executable, launch time, bundle, bundle identifier and the bundle's identity on
//   disk ("device:inode") all match, and exits 3 when no instance matches, so a reused pid, another app or a bundle
//   replaced since is never ended.
// Nevermind never appears and is never ended: this helper, the app that started it and every instance of that app's
// bundle are left out.

func runAppsCommand(_ arguments: [String]) -> Never {
  switch arguments.first ?? "" {
  case "running" where arguments.count == 1: printRunningAppInstances()
  case "force-quit" where arguments.count == 7:
    forceQuitAppInstance(
      arguments[1], arguments[2], arguments[3], bundle: arguments[4], bundleID: arguments[5], bundleFile: arguments[6])
  default:
    fail("Usage: macos-selected-text apps running | apps force-quit <pid> <executable> <started> <bundle> <bundleId> <bundleFile>")
  }
}

func bundlePath(_ app: NSRunningApplication) -> String? {
  app.bundleURL?.standardizedFileURL.resolvingSymlinksInPath().path
}

// nevermindBundle is the bundle of the app that started this helper.
let nevermindBundle: String? = NSRunningApplication(processIdentifier: getppid()).flatMap(bundlePath)

// isNevermind is true for this helper, the app that started it and any instance of that app's bundle.
func isNevermind(_ app: NSRunningApplication) -> Bool {
  let pid = app.processIdentifier
  if pid == getpid() || pid == getppid() { return true }
  guard let own = nevermindBundle, let bundle = bundlePath(app) else { return false }
  return bundle.lowercased() == own.lowercased()
}

// bundleFileIdentity is the identity of the file at path on disk, its device and file number, as "device:inode", the
// form the app writes too: the device as the signed 32-bit dev_t that stat reports, the file number unsigned.
func bundleFileIdentity(_ path: String) -> String? {
  guard
    let attributes = try? FileManager.default.attributesOfItem(atPath: path),
    let device = (attributes[.systemNumber] as? NSNumber)?.int64Value,
    let file = (attributes[.systemFileNumber] as? NSNumber)?.uint64Value
  else { return nil }
  return "\(Int64(Int32(truncatingIfNeeded: device))):\(file)"
}

func appInstanceExecutable(_ app: NSRunningApplication) -> String? {
  app.executableURL?.resolvingSymlinksInPath().path
}

func appInstanceStarted(_ app: NSRunningApplication) -> String? {
  guard let launched = app.launchDate else { return nil }
  return String(Int64((launched.timeIntervalSince1970 * 1000).rounded()))
}

func printRunningAppInstances() -> Never {
  var records: [[String: Any]] = []
  for app in NSWorkspace.shared.runningApplications where !isNevermind(app) {
    guard
      let bundle = bundlePath(app), let executable = appInstanceExecutable(app), let started = appInstanceStarted(app),
      let bundleID = app.bundleIdentifier, !bundleID.isEmpty
    else { continue }
    records.append([
      "pid": Int(app.processIdentifier), "executable": executable, "started": started, "app": bundle,
      "bundleId": bundleID,
    ])
  }
  guard let data = try? JSONSerialization.data(withJSONObject: records) else { fail("cannot encode the apps") }
  FileHandle.standardOutput.write(data)
  exit(0)
}

func forceQuitAppInstance(
  _ pidText: String, _ executable: String, _ started: String, bundle: String, bundleID: String, bundleFile: String
) -> Never {
  guard
    let pid = pid_t(pidText), pid > 1, !bundleID.isEmpty, !bundleFile.isEmpty,
    let app = NSRunningApplication(processIdentifier: pid), !app.isTerminated, !isNevermind(app),
    appInstanceExecutable(app) == executable, appInstanceStarted(app) == started,
    bundlePath(app) == bundle, app.bundleIdentifier == bundleID, bundleFileIdentity(bundle) == bundleFile
  else { fail("the app is not running as it was", code: 3) }
  guard app.forceTerminate() else { fail("the app could not be force quit") }
  exit(0)
}
