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
	"ui/base:SearchWatch.Dispatch":      {callbackSemantic, "the search worker schedules reads and admits results on the owner"},
	"ui/base:SearchWatch.Changes":       {callbackSemantic, "the worker subscribes to the next owner transition"},
	"ui/base:SearchWatch.Content":       {callbackSemantic, "the search worker checks which transcript owns a result"},
	"ui/base:SearchWatch.Updated":       {callbackSemantic, "the search owner reports only admitted results"},
	"ui/base:TranscriptConfig.Gesture":  {callbackEvent, "a primary release completes a selection or click"},
	"ui/base:transcriptPolicy.gesture":  {callbackEvent, "a primary release completes a selection or click"},
	"ui/base:TranscriptConfig.Retired":  {callbackSemantic, "retirement releases host resources after removal"},
	"ui/base:transcriptPolicy.retired":  {callbackSemantic, "retirement releases host resources after removal"},
	"ui/kit:PickerConfig.Source":        {callbackSemantic, "construction passes the source to the picker it lays out"},

	"ui/base:EditSessionConfig.AcceptElements": {callbackSemantic, "a complete proposed document can be declined before publication"},
	"ui/base:EditSession.acceptElements":       {callbackSemantic, "the session admits element changes before mutating any view"},

	"ui/base:CompletionConfig.Accept":         {callbackEvent, "construction retains acceptance after an input action closes the completion"},
	"ui/base:CompletionConfig.CurrentToken":   {callbackProjection, "construction retains the pure offer eligibility query"},
	"ui/base:Completion.accept":               {callbackEvent, "acceptance follows an input action after the completion closes"},
	"ui/base:CompletionConfig.Source":         {callbackSemantic, "following an editor's token or refreshing it starts one lookup on the owner"},
	"ui/base:CompletionConfig.Width":          {callbackProjection, "measurement reads the width a row painter needs for a candidate"},
	"ui/base:Completion.width":                {callbackProjection, "measurement reads the width a row painter needs for a candidate"},
	"ui/base:LookupConfig.Source":             {callbackSemantic, "a question starts one search on the owner"},
	"ui/base:Lookup.source":                   {callbackSemantic, "a question starts one search on the owner"},
	"ui/base:LookupConfig.Answered":           {callbackSemantic, "the latest question's answer reaches whoever asked on the owner"},
	"ui/base:Lookup.answered":                 {callbackSemantic, "the latest question's answer reaches whoever asked on the owner"},
	"ui/base:PickerConfig.Source":             {callbackSemantic, "an edited or reset query starts one lookup on the owner"},
	"ui/base:List.awaiting":                   {callbackProjection, "a list tells observers that the matches for its query are still being looked up"},
	"ui/base:Completion.currentToken":         {callbackProjection, "offer eligibility reads the current editor position without advancing it"},
	"ui/base:ButtonConfig.Activate":           {callbackEvent, "keyboard, pointer and semantic invocation enter the same typed action"},
	"ui/base:ButtonConfig.Availability":       {callbackProjection, "appearance and invocation read the same pure eligibility policy"},
	"ui/base:Dialog.dismissed":                {callbackEvent, "the settled close releases application work, including semantic dismissals"},
	"ui/base:DialogConfig.Dismissed":          {callbackEvent, "construction retains the owner-side dismissal notification"},
	"ui/base:ShortcutsConfig.Do":              {callbackEvent, "an application answers the action a key sequence names"},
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
	"ui/base:FormConfig.Cancel":               {callbackEvent, "construction retains explicit submission cancellation"},
	"ui/base:FormConfig.Check":                {callbackEvent, "construction retains whole-form submission validation"},
	"ui/base:FormConfig.Submit":               {callbackEvent, "construction retains the typed submission action"},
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
	"ui/base:RowPainter":                      {callbackProjection, "a row paints only its assigned cells"},
	"ui/base:RowsConfig.Key":                  {callbackSemantic, "an item is named while the items it belongs to are replaced"},
	"ui/base:collection.key":                  {callbackSemantic, "an item is named while the items it belongs to are replaced"},
	"ui/base:RowsConfig.Text":                 {callbackProjection, "a pattern and a painted row read an item the same way"},
	"ui/base:rows.text":                       {callbackProjection, "a pattern and a painted row read an item the same way"},
	"ui/base:RowsConfig.Act":                  {callbackEvent, "a key, a click on one row and a semantic action enter the same operation on an item"},
	"ui/base:collection.act":                  {callbackEvent, "a key, a click on one row and a semantic action enter the same operation on an item"},
	"ui/base:rowsPolicy.describe":             {callbackProjection, "a control completes a row that is about to be read or painted"},
	"ui/base:rowsPolicy.columns":              {callbackProjection, "items that share a line are laid out by the width each reads at"},
	"ui/base:rowsPolicy.handle":               {callbackEvent, "a control runs an action of its own on the row a key or a click reached"},
	"ui/base:rowsPolicy.choose":               {callbackEvent, "moving the cursor asks for an answer that is kept elsewhere"},
	"ui/base:collection.own":                  {callbackEvent, "a tree opens and closes branches with keys the application's actions do not see"},
	"ui/base:FieldConfig.Check":               {callbackEvent, "an answer is checked when focus leaves it and when its form is submitted"},
	"ui/base:Field.check":                     {callbackEvent, "an answer is checked when focus leaves it and when its form is submitted"},
	"ui/base:ValueConfig.Change":              {callbackEvent, "an owner decides on a request; presentation reads only the value in force"},
	"ui/base:Value.change":                    {callbackEvent, "an owner decides on a request; presentation reads only the value in force"},
	"ui/base:follower.follow":                 {callbackSemantic, "a control derives its own state from a model before anyone hears of the change"},
	"ui/base:follower.wake":                   {callbackSemantic, "a control hears of a change that every follower of the model has followed"},
	"ui/base:TreeConfig.Depth":                {callbackSemantic, "the hierarchy is read while its items are replaced"},
	"ui/base:Tree.depth":                      {callbackSemantic, "the hierarchy is read while its items are replaced"},
	"ui/kit:Cell.Paint":                       {callbackProjection, "a cell painter receives only its frame and base style"},
	"ui/kit:LinkConfig.Exists":                {callbackSemantic, "filesystem evidence is collected by SetLinks or SetText"},
	"ui/kit:DataColumn.Text":                  {callbackProjection, "a cell reads an item as measurement and painting do"},
	"ui/kit:DataColumn.Cell":                  {callbackProjection, "cell construction supplies measurement and painting together"},
	"ui/kit:DataColumn.Compare":               {callbackProjection, "construction hands the pure comparison to the list that orders the items"},
	"ui/kit:Slider.format":                    {callbackProjection, "formatting is a read-only visible projection of a value"},
	"ui/kit:SliderConfig.Format":              {callbackProjection, "construction retains the visible value projection"},
	"ui/kit:Table.Cell":                       {callbackProjection, "cell construction supplies measurement and painting together"},
	"ui/kit:Table.RowStyle":                   {callbackProjection, "row appearance is a read-only projection of its index"},
	"ui/kit:Table.Sorted":                     {callbackProjection, "sort geometry reads caller-owned ordering without changing it"},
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
