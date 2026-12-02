package codemode

import (
	"context"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// filesClassIndex is the class the capability index shows for WriteText, which the host decides from the disk.
const filesClassIndex = "write, or destructive when it replaces a file"

// filesRules are the file changes a program may make, through the extension api's files service. Each one asks the user
// every time, with the exact effect the host prepared: the full path and, for a write, the full text. The host acts only
// in plain folders of the home folder, never in hidden, system or app folders, and only on the item the question showed:
// it checks the path and the item again right before the change. Nothing is deleted for good; Trash moves to the Trash.
func filesRules() map[key]rule {
	op := func(name string) key { return key{protocol.ServiceDesktopFiles, name} }
	return map[key]rule{
		op(protocol.OpWriteText): {class: ClassWrite, label: "Writing a file", prepare: prepareFileWrite, classify: classifyFileWrite,
			indexClass: filesClassIndex, describe: describeFileWrite, subject: fileWriteSubject, journal: journalFileWrite,
			dispatch: dispatchFileChange, disclosesInPrivateTurn: true, asksEveryTime: true},
		op(protocol.OpMove): {class: ClassDestructive, label: "Moving a file", prepare: prepareFileMove,
			describe: describeFileMove, journal: journalFileMove, dispatch: dispatchFileChange, disclosesInPrivateTurn: true},
		op(protocol.OpTrash): {class: ClassDestructive, label: "Moving a file to the Trash", prepare: prepareFileTrash,
			describe: describeFileTrash, journal: journalFileTrash, dispatch: dispatchFileChange},
	}
}

// classifyFileWrite makes a write that replaces a file destructive. The scope is the service, as for every class.
func classifyFileWrite(g *gate) (Class, string) {
	if keptPlan[filePlan](g).replaced != nil {
		return ClassDestructive, protocol.ServiceDesktopFiles
	}
	return ClassWrite, protocol.ServiceDesktopFiles
}

// describeFileWrite is the question of a write: the full path, what it replaces, and the whole text.
func describeFileWrite(g *gate, _ protocol.ServiceCall) string {
	plan := keptPlan[filePlan](g)
	if plan.path == "" {
		return "Write a file"
	}
	if plan.replaced == nil {
		return fmt.Sprintf("Create the file %s with this text:\n\n%s", quotedPath(plan.path), plan.text)
	}
	return fmt.Sprintf("Replace the file %s (%s, edited %s) with this text. Its current text is lost:\n\n%s",
		quotedPath(plan.path), byteSize(plan.replaced.Size), ago(g.clock.Now(), plan.replacedAt()), plan.text)
}

// fileWriteSubject names a write for the model without its text, which the model wrote itself.
func fileWriteSubject(g *gate, _ protocol.ServiceCall) string {
	return "Write the file " + quotedPath(keptPlan[filePlan](g).path)
}

func describeFileMove(g *gate, _ protocol.ServiceCall) string {
	plan := keptPlan[filePlan](g)
	if plan.path == "" {
		return "Move a file"
	}
	return fmt.Sprintf("Move %s %s to %s", plan.kind(), quotedPath(plan.path), quotedPath(plan.to))
}

func describeFileTrash(g *gate, _ protocol.ServiceCall) string {
	plan := keptPlan[filePlan](g)
	if plan.path == "" {
		return "Move a file to the Trash"
	}
	if plan.folder {
		return fmt.Sprintf("Move the folder %s and everything in it to the Trash", quotedPath(plan.path))
	}
	return fmt.Sprintf("Move the file %s to the Trash", quotedPath(plan.path))
}

func journalFileWrite(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	plan := keptPlan[filePlan](g)
	verb := "created"
	if plan.replaced != nil {
		verb = "replaced"
	}
	return fmt.Sprintf("%s the file %s with %s (the user allowed it)", verb, quotedPath(plan.path), byteSize(int64(len(plan.text))))
}

func journalFileMove(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	plan := keptPlan[filePlan](g)
	return fmt.Sprintf("moved %s to %s (the user allowed it)", quotedPath(plan.path), quotedPath(plan.to))
}

func journalFileTrash(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	return fmt.Sprintf("moved %s to the Trash (the user allowed it)", quotedPath(keptPlan[filePlan](g).path))
}

// dispatchFileChange checks the paths and the item again right before the change, then lets the files service make it.
// The call carries the item's identity, so the service checks it once more as it acts.
func dispatchFileChange(g *gate, ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	if err := g.files.stillAsAsked(keptPlan[filePlan](g)); err != nil {
		return failure(api.CodeInvalid, err.Error())
	}
	return g.execute(ctx, key{call.Service, call.Op}, call)
}

// byteSize says how large a file is, in words.
func byteSize(size int64) string {
	switch {
	case size == 1:
		return "1 byte"
	case size < 1024:
		return fmt.Sprintf("%d bytes", size)
	}
	return fmt.Sprintf("%.1f KB", float64(size)/1024)
}
