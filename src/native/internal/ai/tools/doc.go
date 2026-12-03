// Package tools is the set of intent-named tools the conversation offers the model: find and read files, list apps and
// open them, open a link, and read or copy the clipboard. File changes are run_program's, through the files service. Each
// tool reaches the computer only through the platform ports it is given, or through the host operations extensions call
// (HostOperations), and every path a tool names passes the guard first. A tool that changes or exposes something, or
// acts outside Nevermind, asks the user first (Confirm), every time.
//
// Layer: ai. The tool names and their schemas are the model's contract; the copy the transcript shows is the Label and
// the one-line Summarize of each tool.
package tools
