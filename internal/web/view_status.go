package web

// The models of the four status views, VIEWS.md's "Global tableau",
// "Contextual tableau", "Work-blockage tree" and "Contributor work queue".

// TableauView is the model of the global tableau.
type TableauView struct {
	Grid     Grid
	Shown    int      // the rows the grid draws
	Total    int      // the tasks in view
	Branches []Branch // the subtrees an export draws whole; empty on the daemon
}

// ContextualView is the model of the contextual tableau, in either form.
type ContextualView struct {
	Task   *TaskRef   // the task form
	Person string     // the person form
	Grid   Grid       // the task and its children, or the person's own tasks
	Wider  *Wider     // the spine and siblings, in either form
	Blocks []RowBlock // one per row of Grid, in row order
}

// Branch is one child of the root with every row beneath it.
type Branch struct {
	Task    TaskRef
	Beneath int
	Fold    Fold
	Grid    Grid
}

// Grid is one tableau: the columns and the rows.
type Grid struct {
	ID      string
	Caption string
	Columns []Column
	Rows    []Row
	Notes   bool         // the last column holds each row's date and note
	Control *ColumnsForm // the column choice, which task db74 fills; nil draws none
	// Apart is the hidden text after the task of each fold control, which
	// tells the control from that of the same row in another grid of the page.
	Apart string
}

// Column is one gate column, or one run of folded gates.
type Column struct {
	First  Sym
	Last   *Sym   // the last gate of a folded run of several
	Href   string // the legend entry of the gate
	Folded bool
	Count  int // the tasks whose current gate lies in a folded column
}

// Row is one task of a tableau.
type Row struct {
	Task     TaskRef
	Depth    int
	Parent   bool
	Beneath  int      // the rows beneath this one, drawn or not; with no control, those the grid does not draw
	Expand   *Control // the address that draws them; nil when they are drawn or none exist
	Collapse *Control // the address that folds them again; nil when they are not drawn
	Sibling  bool     // a sibling of the person's tasks, in the person form
	Cells    []Cell
	Status   Status
	Fold     Fold     // class "detail": the note and the provenance of the row
	Prov     *RowProv // nil when the provenance is lazy
	ProvFold Fold
}

// Cell is one junction of a tableau.
type Cell struct {
	Syms   []Sym
	Folded bool // the cell of a folded column
	Hist   bool // a historical junction
	Mine   bool // the marked person acts here
	Rank   int  // the severity rank of the state the cell holds, 0 to 3; 0 where it holds none
}

// RowProv is the provenance of a row's cells.
type RowProv struct {
	Status StatusProv
	Chain  []TaskRef // the children a roll-up passes through
	Marks  []MarkProv
}

// MarkProv is the source of the marks at one gate or run of gates.
type MarkProv struct {
	Gates       []Sym
	Marks       []Sym
	Exempt      bool
	Contributor string
	Model       string
	Reviewer    string
	By          *TaskRef // the task whose entry states it; nil for this task's own file
	Own         bool
}

// Wider is either form at detail: its first grid's tasks with their spine and siblings.
type Wider struct {
	Fold Fold
	Grid Grid
}

// RowBlock is the detail of one row of a contextual tableau.
type RowBlock struct {
	Row       *Row
	Next      *Sym
	NextMarks []Sym
}

// ColumnsForm is the column choice as a plain form.
type ColumnsForm struct {
	Fold         Fold
	Action       string
	Hidden       []Meta // the parameters the form keeps
	Name         string // the field name of a gate checkbox
	Gates        []ColumnChoice
	HistName     string
	Hist         bool
	Shown, Total int
	Reset        *Control // the return to the default window; nil when the page shows it
}

// ColumnChoice is one gate in the column choice.
type ColumnChoice struct {
	Sym     Sym
	Key     string
	Checked bool
	Count   int
}

// Unfolded names the parent rows whose children a tableau draws.
type Unfolded struct {
	All      bool     // every parent
	IDs      []string // or these, in display order
	Branches bool     // draw each child of the root with its subtree as a Branch: the export
}

// DefaultUnfolded returns what a level opens on: the root at glance, every
// parent from detail on.
func DefaultUnfolded(l Level, root string) Unfolded {
	if l == Glance {
		return Unfolded{IDs: []string{root}}
	}
	return Unfolded{All: true}
}

// BlockageView is the model of the work-blockage tree.
type BlockageView struct {
	Causes    []Cause
	Next      []Waiting // the requirements not yet due, in display order
	NextUnmet int
}

// Cause is one cause with the tasks it holds.
type Cause struct {
	Anchor   string
	Ord      int
	Kind     string // "requirement", "status", "review", "authorisation" or "pin"
	Task     TaskRef
	Gate     *Sym
	State    *Sym // a status cause's state
	Reason   *Sym // and its reason
	Resolver Person
	Action   string
	Holds    int
	Fold     Fold
	Held     []*Held
	Prov     Fold
	Facts    []Fact
	Commands []string
}

// Held is one task a cause holds, with what it holds in turn.
type Held struct {
	Task   TaskRef
	Parent bool
	Gate   Sym
	Why    string
	Fold   Fold // class "detail"; used when Held is not empty
	Held   []*Held
}

// Fact is one labelled provenance fact.
type Fact struct{ Label, Value string }

// Waiting is one task with its requirements that are not yet due.
type Waiting struct {
	Task     TaskRef
	Status   Status
	Next     Sym
	Fold     Fold
	Edges    []Edge
	Prov     Fold
	Facts    []Fact
	Commands []string
}

// QueueView is the model of the contributor work queue of one person.
type QueueView struct {
	Person string
	Total  int
	Kinds  []QueueKind // always the five kinds, in the order of VIEWS.md
}

// QueueKind is one kind of item.
type QueueKind struct {
	Anchor string
	Ord    int
	Title  string // "Reviews owed"
	Name   string // "reviews owed", for the line of counts
	Count  int
	Why    string // why the kind is empty
	Items  []Run[QueueItem]
}

// QueueItem is one item of a queue.
type QueueItem struct {
	Anchor string
	Task   TaskRef
	Mine   bool
	Gate   Sym
	Agent  *Sym   // the mark of an agent contributor; nil for a person
	Model  string // the junction's model, for an agent
	Since  string // the date of the status
	Cause  string // why a waiting item waits
	Age    string // a reaffirmation's age
	Fold   Fold
	Body   *ItemBody // nil when the detail is lazy
}

// ItemBody is the detail of one item.
type ItemBody struct {
	Criteria     string
	GateName     string
	Gate         Sym
	Authorises   *GateLine   // an authorisation owed at a gate after the definition gate: the definition gate, where it states a field of language 0.5.0; else nil
	Fields       *GateFields // review, ready, waiting: the item's gate's; authorisation: the definition gate's; reaffirmation: nil
	Contributor  string
	Model        string
	ContribBy    *TaskRef
	Reviewer     string
	ReviewerBy   *TaskRef // the task whose entry states the reviewer, or the ancestor whose assignee reviews as the nearest person
	ByDefault    string   // who supplies a default reviewer: "the assignee", "the nearest person" or "by default"; "" where an entry states it
	Self         bool     // the contributor reviews its own work
	References   []Reference
	Requires     []Edge
	Unblocks     []Edge
	Status       Status
	Commit       string
	BriefCommand string
	Brief        *Brief
}

// Brief is the provenance of one item: the text an agent starts from.
type Brief struct {
	Fold Fold
	ID   string
	Text string
	Rows int
}

// Part implements Parter. The one part is "row", keyed by the task id: the
// provenance of that row, from the grid or from a branch. A row whose
// provenance is lazy has none to give.
func (v *TableauView) Part(name, key string) (any, bool) {
	grids := []*Grid{&v.Grid}
	for i := range v.Branches {
		grids = append(grids, &v.Branches[i].Grid)
	}
	return statusRowPart(name, key, grids...)
}

// Part implements Parter. The one part is "row", keyed by the task id: the
// provenance of that row, from the grid or from the wider grid.
func (v *ContextualView) Part(name, key string) (any, bool) {
	grids := []*Grid{&v.Grid}
	if v.Wider != nil {
		grids = append(grids, &v.Wider.Grid)
	}
	return statusRowPart(name, key, grids...)
}

// statusRowPart returns the provenance of the first row with the task id in
// the grids.
func statusRowPart(name, key string, grids ...*Grid) (any, bool) {
	if name != "row" || key == "" {
		return nil, false
	}
	for _, g := range grids {
		for i := range g.Rows {
			if r := &g.Rows[i]; r.Task.ID == key && r.Prov != nil {
				return r.Prov, true
			}
		}
	}
	return nil, false
}

// Part implements Parter. The part is "facts", keyed by the anchor of a cause,
// "cause-N", or of a waiting task, "next-ID": the Cause or the Waiting.
func (v *BlockageView) Part(name, key string) (any, bool) {
	if name != "facts" || key == "" {
		return nil, false
	}
	for i := range v.Causes {
		if v.Causes[i].Anchor == key {
			return &v.Causes[i], true
		}
	}
	for i := range v.Next {
		if "next-"+v.Next[i].Task.ID == key {
			return &v.Next[i], true
		}
	}
	return nil, false
}

// Part implements Parter. The parts are "item" and "brief", keyed by the
// anchor of an item: its ItemBody and its Brief. An item whose detail is lazy
// has no ItemBody to give, and one with no brief has no Brief.
func (v *QueueView) Part(name, key string) (any, bool) {
	if (name != "item" && name != "brief") || key == "" {
		return nil, false
	}
	for _, k := range v.Kinds {
		for _, run := range k.Items {
			for _, items := range [][]QueueItem{run.Shown, run.Rest} {
				for i := range items {
					b := items[i].Body
					if items[i].Anchor != key || b == nil {
						continue
					}
					if name == "item" {
						return b, true
					}
					return b.Brief, b.Brief != nil
				}
			}
		}
	}
	return nil, false
}

var (
	_ Parter = (*TableauView)(nil)
	_ Parter = (*ContextualView)(nil)
	_ Parter = (*BlockageView)(nil)
	_ Parter = (*QueueView)(nil)
)
