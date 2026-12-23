package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type callbackPhase string

const (
	callbackProjection callbackPhase = "projection"
	callbackSemantic   callbackPhase = "semantic"
	callbackEvent      callbackPhase = "event"
)

type callbackRule struct {
	phase  callbackPhase
	reason string
}

// renderingCallbacks classifies every function value retained by a projection
// package. Projection callbacks are the only ones Draw or HeightForWidth may invoke. A
// semantic callback belongs to an explicit model update, and an event callback belongs
// to input handling. Exact source-derived keys make both a new unclassified callback
// and a stale rule fail.
var renderingCallbacks = map[string]callbackRule{
	"ui/base:Dialog.closeRequest":       {callbackEvent, "dismissal is requested from input or an explicit dismiss action"},
	"ui/base:DialogConfig.CloseRequest": {callbackEvent, "dismissal is requested from input or an explicit dismiss action"},
	"ui/base:ListConfig.InteractiveRow": {callbackProjection, "the row painter describes hit regions for the staged frame"},
	"ui/base:rows.interactive":          {callbackProjection, "the row painter describes hit regions for the staged frame"},
	"ui/base:ListConfig.Action":         {callbackEvent, "a completed row press activates one target"},
	"ui/base:rows.onAction":             {callbackEvent, "a completed row press activates one target"},
	"ui/base:SearchWatch.Dispatch":      {callbackSemantic, "the search worker schedules reads and admits results on the owner"},
	"ui/base:SearchWatch.Changes":       {callbackSemantic, "the worker subscribes to the next owner transition"},
	"ui/base:SearchWatch.Content":       {callbackSemantic, "the search worker checks which transcript owns a result"},
	"ui/base:SearchWatch.Updated":       {callbackSemantic, "the search owner reports only admitted results"},
	"ui/base:TranscriptConfig.Gesture":  {callbackEvent, "a primary release completes a selection or click"},
	"ui/base:transcriptPolicy.gesture":  {callbackEvent, "a primary release completes a selection or click"},
	"ui/base:TranscriptConfig.Retired":  {callbackSemantic, "retirement releases host resources after removal"},
	"ui/base:transcriptPolicy.retired":  {callbackSemantic, "retirement releases host resources after removal"},
	"ui/kit:Picker.cancel":              {callbackEvent, "escape requests cancellation of a picker"},
	"ui/kit:PickerConfig.Cancel":        {callbackEvent, "escape requests cancellation of a picker"},
	"ui/kit:PickerConfig.Source":        {callbackSemantic, "a query starts one source lookup"},
	"ui/kit:Picker.source":              {callbackSemantic, "a committed query edit refreshes the source"},
	"ui/kit:PickerConfig.Status":        {callbackEvent, "lookup status belongs to the current request"},
	"ui/kit:Picker.status":              {callbackEvent, "pending and accepted lookups report progress"},
	"ui/kit:Picker.cancelRequest":       {callbackSemantic, "superseded lookups release their work"},

	"ui/base:EditSessionConfig.AcceptElements": {callbackSemantic, "a complete proposed document can be declined before publication"},
	"ui/base:EditSession.acceptElements":       {callbackSemantic, "the session admits element changes before mutating any view"},

	"ui/kit:PickerConfig.Text":                {callbackProjection, "the filter reads searchable text without mutating items"},
	"ui/kit:Picker.text":                      {callbackProjection, "the filter reads searchable text without mutating items"},
	"ui/base:CompletionConfig.Accept":         {callbackEvent, "construction retains acceptance after an input action closes the completion"},
	"ui/base:CompletionConfig.CurrentToken":   {callbackProjection, "construction retains the pure offer eligibility query"},
	"ui/base:FilterConfig.Row":                {callbackProjection, "construction retains matched-row painting within the assigned frame"},
	"ui/base:ListConfig.Row":                  {callbackProjection, "construction retains list-row painting within the assigned frame"},
	"ui/base:TreeConfig.Row":                  {callbackProjection, "construction retains tree-row painting within the assigned frame"},
	"ui/base:SettingsConfig.Change":           {callbackEvent, "construction retains the value change policy invoked by actions"},
	"ui/base:Confirm.unsubscribe":             {callbackEvent, "closing the control revokes its domain owner subscription"},
	"ui/base:Completion.accept":               {callbackEvent, "acceptance follows an input action after the completion closes"},
	"ui/base:completionQuery.cancel":          {callbackSemantic, "superseding a query releases its outstanding work on the owner"},
	"ui/base:completionBinding.lookup":        {callbackSemantic, "binding or refreshing a token starts a lookup on the owner"},
	"ui/base:Completion.currentToken":         {callbackProjection, "offer eligibility reads the current editor position without advancing it"},
	"ui/base:Confirm.check":                   {callbackEvent, "validation follows an answer change or form submission"},
	"ui/base:Filter.rowPainter":               {callbackProjection, "a matched row paints only its assigned frame"},
	"ui/base:Filter.text":                     {callbackSemantic, "item text is read while the filter model is rebuilt"},
	"ui/base:Filter.same":                     {callbackSemantic, "refreshing the source identifies the selected item across the two snapshots"},
	"ui/base:ListConfig.Activate":             {callbackEvent, "the activation key, a click on one row and the semantic action enter the same activation"},
	"ui/base:FilterConfig.Activate":           {callbackEvent, "construction adapts match activation onto the list's activation"},
	"ui/base:rows.activate":                   {callbackEvent, "the activation key, a click on one row and the semantic action enter the same activation"},
	"ui/base:ButtonConfig.Activate":           {callbackEvent, "keyboard, pointer and semantic invocation enter the same typed action"},
	"ui/base:ButtonConfig.Availability":       {callbackProjection, "appearance and invocation read the same pure eligibility policy"},
	"ui/base:Dialog.dismissed":                {callbackEvent, "the settled close releases application work, including semantic dismissals"},
	"ui/base:DialogConfig.Preview":            {callbackEvent, "the modal inspects routed input before the body handles it"},
	"ui/base:DialogConfig.Dismissed":          {callbackEvent, "construction retains the owner-side dismissal notification"},
	"ui/base:bindingsConfig.defaults":         {callbackProjection, "key handling and help read the immutable default map a control supplies"},
	"ui/base:bindingsConfig.do":               {callbackEvent, "a finished key sequence runs the action it names"},
	"ui/base:bindingsConfig.typed":            {callbackEvent, "a key without a binding is offered to the control as text"},
	"ui/base:bindingsConfig.live":             {callbackEvent, "a control refuses keys while it has nothing to act on"},
	"ui/base:bindingsConfig.subject":          {callbackEvent, "a sequence is settled against the item it was typed at"},
	"ui/kit:Frame.Border":                     {callbackProjection, "the box picks its lines from the theme's glyphs when measured and painted"},
	"ui/kit:DialogConfig.Border":              {callbackProjection, "construction passes the line choice to the dialog's panel"},
	"ui/kit:EditorConfig.Prompt":              {callbackProjection, "construction retains the prompt's projection of the theme's glyphs"},
	"ui/kit:Editor.prompt":                    {callbackProjection, "measurement and paint read the prompt from the theme's glyphs"},
	"ui/kit:Panel.title":                      {callbackProjection, "the top label reads its owner during paint"},
	"ui/kit:Panel.footer":                     {callbackProjection, "the bottom label reads its owner during paint"},
	"ui/kit:PanelConfig.Title":                {callbackProjection, "construction retains the live title projection"},
	"ui/kit:PanelConfig.Footer":               {callbackProjection, "construction retains the live footer projection"},
	"ui/base:Dialog.backdrop":                 {callbackProjection, "the backdrop paints only its assigned frame"},
	"ui/base:Dialog.place":                    {callbackProjection, "placement derives geometry without changing the dialog"},
	"ui/base:DialogConfig.Backdrop":           {callbackProjection, "construction retains the backdrop projection"},
	"ui/base:DialogConfig.Place":              {callbackProjection, "construction retains pure dialog placement"},
	"ui/base:Form.cancel":                     {callbackEvent, "cancellation follows the explicit submission identity"},
	"ui/base:editorMovement.run":              {callbackEvent, "a caret movement runs only for an action the editor was asked to do"},
	"ui/base:Form.problem":                    {callbackProjection, "form status projects the current field errors or evidence for a failed form check"},
	"ui/base:Form.check":                      {callbackEvent, "whole-form validation belongs to submission"},
	"ui/base:Form.submit":                     {callbackEvent, "submission invokes application policy once per admitted intent"},
	"ui/base:Form.fieldLook":                  {callbackProjection, "reads the form look during themed field painting"},
	"ui/base:FormConfig.Cancel":               {callbackEvent, "construction retains explicit submission cancellation"},
	"ui/base:FormConfig.Check":                {callbackEvent, "construction retains whole-form submission validation"},
	"ui/base:FormConfig.Submit":               {callbackEvent, "construction retains the typed submission action"},
	"ui/base:FormConfig.FieldLook":            {callbackProjection, "construction retains the live look for themed fields"},
	"ui/base:Tabs.paintTab":                   {callbackProjection, "tab chrome projects the current tab state"},
	"ui/base:TabsConfig.StripRows":            {callbackProjection, "the skin measures the same strip decoration it draws"},
	"ui/base:Tabs.stripRows":                  {callbackProjection, "layout and measurement both project strip height"},
	"ui/base:TabsConfig.PaintTab":             {callbackProjection, "construction retains tab chrome projection"},
	"ui/base:Transcript.stopPublication":      {callbackEvent, "closing the transcript revokes its publication subscription"},
	"ui/base:TranscriptItem.cancel":           {callbackEvent, "removing an item revokes its document subscription"},
	"ui/base:Scroll.place":                    {callbackProjection, "the content finds a revealed target in the layout its reader last saw"},
	"ui/base:scrollCandidate.place":           {callbackProjection, "the content finds a revealed target in the candidate layout"},
	"ui/base:VirtualConfig.Build":             {callbackSemantic, "explicit Resolve materializes a bounded window before preparation"},
	"ui/base:subscription.callback":           {callbackSemantic, "owner-stage changes notify dependent controller projections"},
	"ui/base:History.clone":                   {callbackProjection, "pure snapshot copying also serves read-only history queries"},
	"ui/base:History.equal":                   {callbackSemantic, "duplicate detection belongs to the explicit Add transition"},
	"ui/base:HistoryConfig.Clone":             {callbackProjection, "construction retains the pure value copier used by history queries"},
	"ui/base:HistoryConfig.Equal":             {callbackSemantic, "construction retains duplicate detection for explicit submissions"},
	"ui/base:ChoiceRow":                       {callbackProjection, "a choice row projects the option's cursor and taken states"},
	"ui/base:rows.rowPainter":                 {callbackProjection, "a list row paints only its assigned frame"},
	"ui/base:MultiSelect.check":               {callbackEvent, "validation follows a selection change"},
	"ui/base:choiceList.sameIdentity":         {callbackProjection, "choice identity is a stable read-only relation"},
	"ui/base:Select.check":                    {callbackEvent, "validation follows a selection change"},
	"ui/base:Settings.changeValue":            {callbackEvent, "a value changes only in response to an action"},
	"ui/base:Table.sortColumns":               {callbackSemantic, "ordering is rebuilt by an explicit sort operation"},
	"ui/base:Text.check":                      {callbackEvent, "validation follows an edit or form transition"},
	"ui/base:fieldCheck.current":              {callbackProjection, "a validation receipt only compares its checked answer with the current owner"},
	"ui/base:TextConfig.Check":                {callbackEvent, "construction retains checking for edits and form transitions"},
	"ui/base:SelectConfig.Check":              {callbackEvent, "construction retains checking for choice transitions"},
	"ui/base:ListConfig.Same":                 {callbackProjection, "construction retains pure item identity for replacement"},
	"ui/base:FilterConfig.Same":               {callbackSemantic, "construction retains the identity comparison for source refresh"},
	"ui/base:rows.indexOf":                    {callbackProjection, "identity lookup borrows the collection for read-only comparison"},
	"ui/base:SelectConfig.Same":               {callbackProjection, "construction retains pure choice identity"},
	"ui/base:MultiSelectConfig.Check":         {callbackEvent, "construction retains checking for selection transitions"},
	"ui/base:MultiSelectConfig.Same":          {callbackProjection, "construction retains pure choice identity"},
	"ui/base:ConfirmConfig.Check":             {callbackEvent, "construction retains checking for confirmation and form transitions"},
	"ui/base:Tree.rowPainter":                 {callbackProjection, "a tree row paints only its assigned frame"},
	"ui/kit:Cell.Paint":                       {callbackProjection, "a cell painter receives only its frame and base style"},
	"ui/kit:LinkConfig.Exists":                {callbackSemantic, "filesystem evidence is collected by SetLinks or SetText"},
	"ui/kit:Settings.label":                   {callbackProjection, "a label is a read-only visible projection of an item"},
	"ui/kit:Settings.value":                   {callbackProjection, "a value is a read-only visible projection of an item"},
	"ui/kit:SettingsConfig.Label":             {callbackProjection, "construction retains the visible item projection"},
	"ui/kit:SettingsConfig.Value":             {callbackProjection, "construction retains the visible item projection"},
	"ui/kit:Slider.format":                    {callbackProjection, "formatting is a read-only visible projection of a value"},
	"ui/kit:SliderConfig.Format":              {callbackProjection, "construction retains the visible value projection"},
	"ui/kit:Table.Cell":                       {callbackProjection, "cell construction supplies measurement and painting together"},
	"ui/kit:Table.RowStyle":                   {callbackProjection, "row appearance is a read-only projection of its index"},
	"ui/kit:Table.Sorted":                     {callbackProjection, "sort geometry reads caller-owned ordering without changing it"},
	"ui/kit:Tree.text":                        {callbackProjection, "node text is a read-only visible projection of an item"},
	"ui/kit:TreeConfig.Text":                  {callbackProjection, "construction retains the visible node projection"},
	"ui/core/content:Renderer":                {callbackSemantic, "configured renderers prepare passive content during explicit dispatch"},
	"ui/core/content:documentListener.fn":     {callbackSemantic, "owner-stage source or projection transitions notify document consumers"},
	"extensions/markdown:IncrementalRenderer": {callbackSemantic, "preparing a new document snapshot settles content before layout"},

	"extensions/markdown:Look.RenderCode": {callbackSemantic, "code blocks are prepared while source is parsed into an owned document"},
}

func TestEveryRetainedRenderingCallbackHasOnePhase(t *testing.T) {
	root := repoRoot(t)
	found := make(map[string]bool)
	for _, directory := range renderingPackages {
		entries, err := os.ReadDir(filepath.Join(root, directory))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			path := filepath.Join(root, directory, entry.Name())
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, declaration := range file.Decls {
				typeDeclaration, ok := declaration.(*ast.GenDecl)
				if !ok || typeDeclaration.Tok != token.TYPE {
					continue
				}
				for _, specification := range typeDeclaration.Specs {
					specification := specification.(*ast.TypeSpec)
					switch declared := specification.Type.(type) {
					case *ast.FuncType:
						found[directory+":"+specification.Name.Name] = true
					case *ast.StructType:
						for _, field := range declared.Fields.List {
							if _, ok := field.Type.(*ast.FuncType); !ok {
								continue
							}
							for _, name := range field.Names {
								found[directory+":"+specification.Name.Name+"."+name.Name] = true
							}
						}
					}
				}
			}
		}
	}
	for _, problem := range callbackPhaseProblems(found, renderingCallbacks) {
		t.Error(problem)
	}
}

func callbackPhaseProblems(found map[string]bool, rules map[string]callbackRule) []string {
	var problems []string
	for callback := range found {
		rule, ok := rules[callback]
		if !ok {
			problems = append(problems,
				fmt.Sprintf("retained rendering callback %s has no projection, semantic, or event phase", callback))
			continue
		}
		if rule.reason == "" {
			problems = append(problems, fmt.Sprintf("rendering callback %s has no phase reason", callback))
		}
		switch rule.phase {
		case callbackProjection, callbackSemantic, callbackEvent:
		default:
			problems = append(problems,
				fmt.Sprintf("rendering callback %s has unknown phase %q", callback, rule.phase))
		}
	}
	for callback := range rules {
		if !found[callback] {
			problems = append(problems, fmt.Sprintf("rendering callback phase %s is stale", callback))
		}
	}
	slices.Sort(problems)
	return problems
}

func TestRenderingCallbackPhaseRegistryRejectsIncompleteClaims(t *testing.T) {
	found := map[string]bool{
		"sample:Blank": true, "sample:Good": true,
		"sample:Missing": true, "sample:Unknown": true,
	}
	rules := map[string]callbackRule{
		"sample:Blank":   {phase: callbackProjection},
		"sample:Good":    {phase: callbackProjection, reason: "read-only projection"},
		"sample:Stale":   {phase: callbackEvent, reason: "no longer declared"},
		"sample:Unknown": {phase: "surprise", reason: "not a real phase"},
	}
	want := []string{
		"rendering callback phase sample:Stale is stale",
		"rendering callback sample:Blank has no phase reason",
		`rendering callback sample:Unknown has unknown phase "surprise"`,
		"retained rendering callback sample:Missing has no projection, semantic, or event phase",
	}
	if got := callbackPhaseProblems(found, rules); !slices.Equal(got, want) {
		t.Fatalf("phase problems = %q, want %q", got, want)
	}
}
