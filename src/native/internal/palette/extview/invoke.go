package extview

import (
	"github.com/pablopunk/nvm/native/internal/diag"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/search"
)

// invoke starts the extension's action. The palette stays open while it runs; finish decides what the result does.
// A declarative action is performed by the host instead, with no extension call.
func (s *Session) invoke(h search.Host, r route) {
	diag.ActionTrace("extension-enter", logx.F{"extension_run": r.action.Kind == api.ActionRun, "dismissed": s.dismissed})
	if r.guardsOperations() && !actionSupported(s.deps, r.action) {
		h.Toast("This action requires an operation unavailable on this system.")
		return
	}
	if r.action.Kind == api.ActionShellExec {
		s.runShellAction(h, r)
		return
	}
	if r.action.Kind == api.ActionSystem && r.action.Op != "quit" && r.action.Op != "restart-app" && s.deps.SystemCommand != nil {
		h.Hide()
		s.deps.SystemCommand(r.extID, r.action.Op, r.action.Setting, r.identity, func(failure string) {
			if failure != "" {
				h.Toast(failure)
			}
		})
		return
	}
	if r.action.Kind == api.ActionQuickLook {
		s.previewDeclaredFile(h, r)
		return
	}
	if r.action.Kind == api.ActionToggleSetting {
		s.toggleDeclaredSetting(h, r)
		return
	}
	if r.action.Kind != api.ActionRun {
		s.runDeclared(h, r)
		return
	}
	if r.action.Ref == nil {
		h.Toast(unavailableMessage)
		return
	}
	in := api.Invocation{Ref: *r.action.Ref, Background: r.action.Background, Launch: r.launch, OnArgumentsOutcome: r.listener.Outcome}
	if !r.command {
		in.Installation = r.identity
	}
	opening := s.prepareCommandOpening(h, r, &in)
	pending := opening.pending
	current := beginOutcomeAction(h, func() bool { return r.action.DismissAfterRun || !s.dismissed })
	invoke := s.deps.userActionInvoker()
	if r.command && s.deps.InvokeCommand != nil {
		invoke = s.deps.InvokeCommand
	} else if r.viewIntent && s.deps.InvokeViewAction != nil {
		invoke = s.deps.InvokeViewAction
	}
	if invoke == nil {
		if pending != nil {
			h.Pop()
		}
		h.Toast(unavailableMessage)
		return
	}
	done := func(result api.Result, failure *api.Failure) {
		s.completeInvocation(h, r, in, opening, current, result, failure)
	}
	if pending != nil && s.deps.InvokeCommandContext != nil {
		s.deps.InvokeCommandContext(pending.workContext, r.extID, in, done)
	} else {
		invoke(r.extID, in, done)
	}
}

// validInitialView rejects extension-provided initial content before it can start any host operations.
func validInitialView(view *api.View) bool {
	return view != nil && (api.Command{ID: "initial", Title: "initial", InitialView: view}).Validate() == nil
}

// popPendingPage removes the loading page a command pushed before its result replaces it. A palette a shortcut opened
// would hide on a plain Pop, because that page is its entry view; swapping it for the result is not the user going back.
func popPendingPage(h search.Host) {
	if quiet, ok := h.(interface{ PopPage() }); ok {
		quiet.PopPage()
		return
	}
	h.Pop()
}

type commandOpening struct {
	identity        any
	pending         *Session
	initialPending  bool
	snapshotVersion uint64
	staleHashes     map[[32]byte]bool
}

func (s *Session) prepareCommandOpening(h search.Host, r route, in *api.Invocation) commandOpening {
	var opening commandOpening
	var snapshotPaths map[[32]byte]bool
	if r.command && !in.Background && !r.carriesArguments() && s.deps.CommandSnapshots != nil && s.deps.CommandSnapshotIdentity != nil {
		opening.identity = s.deps.CommandSnapshotIdentity(r.extID)
		snapshot := s.deps.CommandSnapshots.openingSnapshot(opening.identity, in.Ref)
		opening.staleHashes, snapshotPaths = snapshot.staleHashes, snapshot.paths
		in.ProtectSnapshot = snapshot.protected
		if snapshot.found {
			opening.snapshotVersion = snapshot.version
			snapshot.view.Refresh = nil
			opening.pending = s.navigationChild(r.extID, snapshot.view, "", snapshot.evidence)
			opening.pending.snapshotRef, opening.pending.snapshotIdentity = &in.Ref, opening.identity
			opening.pending.snapshotSourcePaths = snapshotPaths
			opening.pending.snapshotPending = true
			h.Push(opening.pending.Open(h))
			in.OnSnapshotDenied = opening.pending.snapshotDenialHandler(snapshotPaths, opening.snapshotVersion)
		}
	}
	if opening.pending == nil && r.command && !in.Background && !r.action.DismissAfterRun && validInitialView(r.initialView) {
		view := api.View{Kind: r.initialView.Kind, Title: r.initialView.Title, Size: r.initialView.Size, Grid: r.initialView.Grid}
		view.IsLoading = true
		opening.pending = s.navigationChild(r.extID, view, "")
		opening.initialPending = true
		opening.pending.snapshotPending = true
		h.Push(opening.pending.Open(h))
	}
	in.AwaitInitialView = opening.pending != nil
	return opening
}

func (s *Session) completeInvocation(h search.Host, r route, in api.Invocation, opening commandOpening, current func(bool) bool, result api.Result, failure *api.Failure) {
	pending := opening.pending
	diag.ActionTrace("extension-complete", logx.F{"failed": failure != nil, "has_view": result.View != nil, "push": result.Navigation == api.NavPush, "replace": result.Navigation == api.NavReplace, "dismissed": s.dismissed})
	if in.ProtectSnapshot {
		filterSnapshotDenied(&result, opening.staleHashes)
	}
	if result.DataChanged {
		s.revalidateMutation()
	}
	owns := current(failure == nil) && !(s.dismissed && !r.action.DismissAfterRun)
	if r.listener.Settled != nil {
		r.listener.Settled(failure, owns)
	}
	if !owns {
		return
	}
	if pending != nil {
		if pending.dismissed {
			return
		}
		if opening.initialPending && failure != nil {
			pending.snapshotPending = false
			pending.loading, pending.failure = false, failure
			pending.refreshHost()
			return
		}
		if s.deps.CommandSnapshots != nil {
			s.deps.CommandSnapshots.RemoveVersion(opening.identity, in.Ref, opening.snapshotVersion)
		}
		popPendingPage(h)
	}
	if opening.identity != nil && failure == nil && result.View != nil && result.View.Kind == api.ViewGrid && (result.Navigation == "" || result.Navigation == api.NavPush) && result.Next == nil && result.Toast == nil {
		child := s.navigationChild(r.extID, *result.View, result.Navigation, result.SnapshotEvidence)
		child.snapshotRef, child.snapshotIdentity = &in.Ref, opening.identity
		child.snapshotSourcePaths = verifiedSnapshotPaths(result.View.Items, result.SnapshotEvidence)
		if pending != nil {
			pending.lendShownGridImagesTo(child)
		}
		child.rememberVerifiedSnapshot(result.SnapshotEvidence)
		h.Push(child.Open(h))
		return
	}
	s.finish(h, r.extID, r.action.Title, result, failure)
}
