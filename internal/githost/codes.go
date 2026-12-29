package githost

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Every failure of Git hosting has a code, such as CG-301, that stays the
// same between releases while its words may change. codes.json holds what
// each one means and what to do about it; the panel is built from the same
// file, and docs/GIT-ERRORS.md is written from it (codes_test.go).
//
// The hundreds say where it went wrong: 1 signing in, 2 pushes, 3
// repositories and what is in them, 4 importing, 5 copies to GitHub, 6 builds, 7
// pull requests, 9 the server itself. A code is never given a new meaning
// or used again, and none looks like an HTTP status (400-409, 500-509).

// Code names one kind of failure.
type Code string

const (
	CodeSignIn       Code = "CG-101"
	CodeBadToken     Code = "CG-102"
	CodeTokenOwner   Code = "CG-103"
	CodeTokenReads   Code = "CG-104"
	CodeTokenInvalid Code = "CG-105"
	CodeNoToken      Code = "CG-106"
	CodePersonReads  Code = "CG-107"

	CodeRewrite       Code = "CG-201"
	CodeDeleteDefault Code = "CG-202"
	CodePushTooLarge  Code = "CG-203"
	CodeBadObjects    Code = "CG-204"
	CodePushBusy      Code = "CG-205"
	CodeRefUpdate     Code = "CG-206"
	CodePushName      Code = "CG-207"
	CodePushRefused   Code = "CG-208"
	CodeTagProtected  Code = "CG-210"
	CodeTagsUnread    Code = "CG-211"
	CodePushSecret    Code = "CG-212"
	CodePushFileSize  Code = "CG-213"
	CodePushBlocked   Code = "CG-214"

	CodeBuildRequired Code = "CG-220"
	CodeBuildsUnread  Code = "CG-221"

	CodeNoRepo       Code = "CG-301"
	CodeRepoName     Code = "CG-302"
	CodeRepoExists   Code = "CG-303"
	CodeRepoBusy     Code = "CG-304"
	CodeSetting      Code = "CG-305"
	CodeNoRef        Code = "CG-306"
	CodeRefName      Code = "CG-307"
	CodeRefExists    Code = "CG-308"
	CodeCommitGone   Code = "CG-309"
	CodeNoPath       Code = "CG-310"
	CodePath         Code = "CG-311"
	CodeEmpty        Code = "CG-312"
	CodeNoTrash      Code = "CG-313"
	CodePurgeConfirm Code = "CG-314"
	CodeDamaged      Code = "CG-315"

	CodeNoRelease         Code = "CG-321"
	CodeReleaseExists     Code = "CG-322"
	CodeReleaseText       Code = "CG-323"
	CodeReleaseFileName   Code = "CG-324"
	CodeReleaseFileExists Code = "CG-325"
	CodeNoReleaseFile     Code = "CG-326"
	CodeReleaseFull       Code = "CG-327"
	CodeReleaseUpload     Code = "CG-328"
	CodeReleaseTagHere    Code = "CG-329"

	CodePullDenied  Code = "CG-411"
	CodePullNoRepo  Code = "CG-412"
	CodePullReach   Code = "CG-413"
	CodePullDamaged Code = "CG-414"
	CodePull        Code = "CG-415"

	CodeImportAddress  Code = "CG-421"
	CodeImportInside   Code = "CG-422"
	CodeImportRedirect Code = "CG-423"
	CodeImportSignIn   Code = "CG-424"
	CodeImportNoRepo   Code = "CG-425"
	CodeImportReach    Code = "CG-426"
	CodeImportCert     Code = "CG-427"
	CodeImport         Code = "CG-428"
	CodeImportDamaged  Code = "CG-429"

	CodeCopyAddress     Code = "CG-521"
	CodeCopyNoToken     Code = "CG-522"
	CodeCopyBehind      Code = "CG-523"
	CodeCopyDenied      Code = "CG-524"
	CodeCopyNoRepo      Code = "CG-525"
	CodeCopyReach       Code = "CG-526"
	CodeCopy            Code = "CG-527"
	CodeCopyTokenFormat Code = "CG-528"
	CodeCopyRule        Code = "CG-529"
	CodeCopyOff         Code = "CG-530"
	CodeNoticeAddress   Code = "CG-531"
	CodeNoticeSend      Code = "CG-532"
	CodeHookAddress     Code = "CG-541"
	CodeHookSend        Code = "CG-542"
	CodeDepsNone        Code = "CG-551"
	CodeDepsAsk         Code = "CG-552"
	CodeNoAur           Code = "CG-561"
	CodeAurFiles        Code = "CG-562"
	CodeAurNotReady     Code = "CG-563"
	CodeAurNoKey        Code = "CG-564"
	CodeAurReach        Code = "CG-565"
	CodeAurHostKey      Code = "CG-566"
	CodeAurDenied       Code = "CG-567"
	CodeAurMoved        Code = "CG-568"
	CodeAurRefused      Code = "CG-569"

	CodeNoBuild Code = "CG-601"

	CodeNoPull       Code = "CG-701"
	CodePullBranches Code = "CG-702"
	CodePullNoBranch Code = "CG-703"
	CodePullNothing  Code = "CG-704"
	CodePullExists   Code = "CG-705"
	CodePullText     Code = "CG-706"
	CodePullState    Code = "CG-707"
	CodePullRecords  Code = "CG-708"
	CodeMergeClash   Code = "CG-711"
	CodeMergeForward Code = "CG-712"
	CodeMergeOldGit  Code = "CG-713"
	CodeMergeMoved   Code = "CG-714"
	CodeMergeWho     Code = "CG-715"
	CodeMergeMethod  Code = "CG-716"
	CodeMergeUndo    Code = "CG-717"
	CodeMergeBuilds  Code = "CG-718"
	CodeMergeNoBuild Code = "CG-719"
	CodeNoNote       Code = "CG-720"
	CodeTodoText     Code = "CG-731"
	CodeNoTodo       Code = "CG-732"
	CodeTodoRecords  Code = "CG-733"

	CodeOff        Code = "CG-901"
	CodeServerBusy Code = "CG-902"
	CodeTimeout    Code = "CG-903"
	CodeGit        Code = "CG-904"
	CodeSave       Code = "CG-905"
	CodeOutput     Code = "CG-906"
	CodeGitMissing Code = "CG-907"
	CodeRequest    Code = "CG-908"
	CodeAddress    Code = "CG-909"
)

// CodeInfo is what codes.json says about a code.
type CodeInfo struct {
	Code  Code   `json:"code"`
	Kind  Kind   `json:"kind"`
	Title string `json:"title"`
	Cause string `json:"cause"`
	Fix   string `json:"fix"`
}

//go:embed codes.json
var codesJSON []byte

var codes = readCodes()

func readCodes() map[Code]CodeInfo {
	var list []CodeInfo
	if err := json.Unmarshal(codesJSON, &list); err != nil {
		panic("githost: codes.json: " + err.Error()) // built in, and read by the tests
	}
	m := make(map[Code]CodeInfo, len(list))
	for _, c := range list {
		m[c.Code] = c
	}
	return m
}

// Info is what a code means.
func (c Code) Info() CodeInfo { return codes[c] }

// Errf is a failure with its code and a message fit to show a person.
func Errf(c Code, format string, a ...any) *Error {
	return &Error{Code: c, Kind: c.Info().Kind, Msg: fmt.Sprintf(format, a...)}
}
