package api

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

var (
	sides         = []string{Left, Right, Up, Down}
	agentStatuses = []string{AgentBlocked, AgentDone, AgentWorking, AgentIdle, AgentUnknown}
	eols          = []string{EOLLF, EOLCRLF, EOLMixed}
	fileKinds     = []string{FileKindFile, FileKindDir, FileKindLink, FileKindOther}
	fileMarks     = []string{MarkIgnored, MarkStaged, MarkNew, MarkModified, MarkConflict}
	sudoKeeps     = []string{SudoOnce, SudoFiveMinutes, SudoFifteenMinutes, SudoConnection}
	actions       = []string{ActionDone, ActionFailed}
)

// values holds the allowed values of the string fields that have a fixed set,
// by their key of fieldDocs. Commands, the schema and the server all take them
// from here. For a slice or a map they are those of its entries.
var values = map[string][]string{
	"api.PaneSplit.direction":      sides,
	"api.PaneDirection.direction":  sides,
	"api.PaneSwap.direction":       sides,
	"api.PaneMove.direction":       sides,
	"api.PaneEven.side":            sides,
	"api.PaneRatio.side":           sides,
	"api.PaneZoom.mode":            {ZoomToggle, ZoomOn, ZoomOff},
	"api.PaneInputSet.right_click": {RightClickMenu, RightClickPane},
	"api.LayoutNode.direction":     {Right, Down},
	"api.TerminalScroll.direction": {Up, Down},
	"api.TerminalScroll.source":    {ScrollWheel, ScrollPageKey},
	"api.EventsWait.agent_status":  agentStatuses,
	"api.WindowTitleResult.reason": {TitleSet, TitleCleared, TitleNoClient},
	"api.AgentRule.source":         {"bundled", "downloaded", "override"},
	"api.PaneRead.source":          {SourceScreen, SourceHistory},
	"api.AgentRead.source": {
		AgentSourceVisible, AgentSourceRecent, AgentSourceRecentUnwrapped, AgentSourceDetection},
	"api.AgentPrompt.until":     {AgentIdle, AgentWorking, AgentBlocked, AgentDone, AgentUnknown},
	"api.AgentWait.until":       {AgentIdle, AgentWorking, AgentBlocked, AgentDone, AgentUnknown},
	"api.PaneReportAgent.state": {AgentWorking, AgentBlocked, AgentIdle},
	"api.NotificationShow.position": {
		NotifyTopLeft, NotifyTopRight, NotifyBottomLeft, NotifyBottomRight},
	"api.NotificationShow.sound":    {SoundNone, SoundDone, SoundRequest},
	"api.NotificationResult.reason": {NotifyShown, NotifyDisabled, NotifyRateLimited, NotifyBusy, NotifyNoClient},
	"api.NotificationAnswer.reason": {NotifyShown, NotifyDisabled, NotifyBusy, NotifyNoClient},
	"api.CommandRun.type":           {CommandBackground, CommandInPane, CommandInPopup},
	"api.PaneCopy.do": append([]string{
		CopyStart, CopyStop, CopySelect, CopySelectLines, CopyUnselect, CopyFind, CopyYank}, CopyMotions...),
	"api.ClientTheme.scheme":       {SchemeDark, SchemeLight},
	"api.Pane.status":              {StatusStarting, StatusRunning, StatusFailed},
	"api.Pane.agent_status":        agentStatuses,
	"api.State.agent_status":       agentStatuses,
	"api.Event.space_agents":       agentStatuses,
	"api.Event.tab_agents":         agentStatuses,
	"api.AgentInfo.status":         agentStatuses,
	"api.AgentDetection.state":     {AgentBlocked, AgentWorking, AgentIdle, AgentUnknown},
	"api.AgentDetection.skipped":   {SkipSelfReport, SkipHooks},
	"api.WorktreeProgram.status":   agentStatuses,
	"api.CloseCheck.ends_detached": {EndsAll, EndsOthers},
	"api.Integration.state":        {IntegrationInstalled, IntegrationOutdated, IntegrationAvailable, IntegrationNotFound},
	"api.IntegrationFile.action":   {"create", "modify", "delete"},
	"api.MouseResult.route":        {MouseToProgram, MouseScrolled, MouseToClient},
	"api.FileEntry.kind":           fileKinds,
	"api.FileMatch.kind":           fileKinds,
	"api.FileMatch.mark":           fileMarks,
	"api.FileContent.status":       {FileText, FileBinary, FileTooLarge},
	"api.FileContent.eol":          eols,
	"api.FilesWrite.eol":           eols,
	"api.DraftWrite.eol":           eols,
	"api.Draft.eol":                eols,
	"api.FileMatches.end":          {SearchEntries, SearchTime, SearchMatches, SearchCanceled},
	"api.FileMarks.marks":          fileMarks,
	"api.FileWritten.status":       {FileSaved, FileChanged},
	"api.FileRemoved.status":       {FileGone, FileNotEmpty},
	"api.EntryMoved.status":        {FileMoved, FileExists, FileFailed, FileApart},
	"api.EntryRemoved.status":      {FileGone, FileNotEmpty, FileFailed},
	"api.EntryUndone.status":       {FileUndone, FileKept, FileNoTrash},
	"api.EntryTrashed.status":      {FileTrashed, FileNoTrash, FileFailed},
	"api.TrashEntry.kind":          fileKinds,
	"api.TrashOutcome.status":      {FileRestored, FileGone, FileKept},
	"api.SudoStart.keep":           sudoKeeps,
	"api.SudoState.keep":           sudoKeeps,
	"api.SharedFolder.reason":      {SharedOwner, SharedEveryone, SharedGroup, SharedEntry, SharedUnknown},
	"api.SudoState.status":         {SudoClosed, SudoAsksPassword, SudoAsksConsent, SudoOpen},
	"api.GitDone.status":           actions,
	"api.WorktreeOpened.status":    actions,
	"api.WorktreeRemoved.status":   actions,
	"api.GitCommitted.status":      {CommitDone, CommitFailed, CommitPublished},
}

// Allowed returns the allowed values of the string field with the JSON name
// field in the type of args, nil if any string will do.
func Allowed(args any, field string) []string {
	for _, f := range Fields(reflect.TypeOf(args)) {
		if f.Name == field {
			return values[f.Key]
		}
	}
	return nil
}

// CheckValues reports a string field of args that holds a value outside its
// set. An empty one counts as not given.
func CheckValues(args any) error {
	v := reflect.ValueOf(args)
	if v.Kind() != reflect.Struct {
		return nil
	}
	for _, f := range Fields(v.Type()) {
		allowed := values[f.Key]
		if allowed == nil || f.Type.Kind() != reflect.String {
			continue
		}
		if s := v.FieldByIndex(f.Index).String(); s != "" && !slices.Contains(allowed, s) {
			shown := strings.ToValidUTF8(s[:min(len(s), 16)], "")
			return fmt.Errorf("%s %q is not one of %s", f.Name, shown, strings.Join(allowed, ", "))
		}
	}
	return nil
}
