package isoxml

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// vNode is an element of a validated XML file, kept with its attributes as
// written, so that unknown and unparsable attributes can be reported.
type vNode struct {
	tag      string
	attrs    []vAttr
	children []*vNode
	parent   *vNode
	line     int
	rule     *elementRule
	label    string
	oid      int64
	hasOID   bool
	id       string
	hasID    bool
	// oids indexes the children by object ID.
	oids map[int64][]*vNode
}

type vAttr struct {
	key   string
	value string
}

func (n *vNode) attr(key string) (string, bool) {
	for _, a := range n.attrs {
		if a.key == key {
			return a.value, true
		}
	}
	return "", false
}

type vDoc struct {
	file    string
	section RuleSection
	root    *vNode
}

var (
	errMultipleRoots = errors.New("more than one root element")
	errUnexpectedEnd = errors.New("unexpected end element")
)

// parseValidationDoc reads an XML file into a tree of vNodes. A file that is
// not well-formed yields no document and an xml.malformed finding without a
// severity, which the caller sets. The error is non-nil only for
// ErrSetTooLarge.
func parseValidationDoc(rs *RuleSet, section RuleSection, name string, r io.Reader) (*vDoc, Finding, error) {
	dec := NewXMLDecoder(r)
	doc := &vDoc{file: name, section: section}
	var stack []*vNode
	malformed := func(err error) (*vDoc, Finding, error) {
		if errors.Is(err, ErrSetTooLarge) {
			return nil, Finding{}, fmt.Errorf("%w: %s", err, name)
		}
		line, _ := dec.InputPos()
		return nil, Finding{
			Rule:     RuleXMLMalformed,
			Location: Location{File: name, Line: line},
			Value:    name,
			Message:  err.Error(),
		}, nil
	}
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return malformed(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			line, _ := dec.InputPos()
			n := &vNode{tag: qualifiedName(t.Name), line: line}
			for _, a := range t.Attr {
				n.attrs = append(n.attrs, vAttr{key: qualifiedName(a.Name), value: a.Value})
			}
			n.rule = rs.element(section, n.tag)
			n.identify()
			if len(stack) == 0 {
				if doc.root != nil {
					return malformed(errMultipleRoots)
				}
				doc.root = n
			} else {
				n.parent = stack[len(stack)-1]
				n.parent.children = append(n.parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 || stack[len(stack)-1].tag != qualifiedName(t.Name) {
				return malformed(fmt.Errorf("%w </%s>", errUnexpectedEnd, qualifiedName(t.Name)))
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 || doc.root == nil {
		return malformed(io.ErrUnexpectedEOF)
	}
	return doc, Finding{}, nil
}

func qualifiedName(n xml.Name) string {
	if n.Space == "" {
		return n.Local
	}
	return n.Space + ":" + n.Local
}

// identify sets the ID, object ID and label of an element as IO-Tool's Java
// validator does.
func (n *vNode) identify() {
	if n.rule == nil {
		return
	}
	n.label = n.rule.name
	labelled := false
	for _, a := range n.rule.attrs {
		v, ok := n.attr(a.key)
		if !ok {
			continue
		}
		switch a.typ {
		case attrTypeID:
			if v != "" {
				n.id, n.hasID = v, true
			}
		case attrTypeOID:
			if oid, ok := parseJavaInt(v, decimalBase, int32Bits); ok {
				n.oid, n.hasOID = oid, true
			}
		case attrTypeString:
			if !labelled && v != "" && isLabelName(a.name) {
				n.label, labelled = v, true
			}
		}
	}
	switch {
	case n.hasID:
		n.label = n.id
	case n.hasOID:
		n.label = strconv.FormatInt(n.oid, 10)
	}
}

func isLabelName(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, "designator") || strings.HasSuffix(name, "label") || strings.HasSuffix(name, "name")
}

// checkScope says which elements of a document report findings.
type checkScope int

const (
	scopeAll checkScope = iota
	// scopeRootAndChildren reports the root and its children except XFR
	// elements: IO-Tool's Java scope for TASKDATA.XML.
	scopeRootAndChildren
	// scopeChildrenOfRoot reports only the children of the root: IO-Tool's
	// Java scope for external files.
	scopeChildrenOfRoot
)

const (
	tagExternalFileReference = "XFR"
	tagTask                  = "TSK"
	tagTimeLog               = "TLG"
	tagAttachedFile          = "AFE"
	depthRoot                = 1
	depthChild               = 2
)

func (s checkScope) reports(n *vNode, depth int) bool {
	switch s {
	case scopeRootAndChildren:
		return depth == depthRoot || depth == depthChild && n.tag != tagExternalFileReference
	case scopeChildrenOfRoot:
		return depth == depthChild
	}
	return true
}

type checker struct {
	rs     *RuleSet
	ioTool bool
	ids    map[string][]*vNode
}

func newChecker(rs *RuleSet, ioTool bool) *checker {
	return &checker{rs: rs, ioTool: ioTool, ids: map[string][]*vNode{}}
}

// register indexes the IDs and object IDs of a document for references.
func (c *checker) register(doc *vDoc) {
	walkNodes(doc.root, func(n *vNode) {
		if n.hasID {
			c.ids[n.id] = append(c.ids[n.id], n)
		}
		if n.hasOID && n.parent != nil {
			if n.parent.oids == nil {
				n.parent.oids = map[int64][]*vNode{}
			}
			n.parent.oids[n.oid] = append(n.parent.oids[n.oid], n)
		}
	})
}

func walkNodes(n *vNode, fn func(*vNode)) {
	fn(n)
	for _, c := range n.children {
		walkNodes(c, fn)
	}
}

// check returns the findings of the elements of doc that scope reports, in
// document order.
func (c *checker) check(doc *vDoc, scope checkScope) []Finding {
	var out []Finding
	var trail []LocationElement
	var visit func(n *vNode, depth int)
	visit = func(n *vNode, depth int) {
		trail = append(trail, LocationElement{Tag: n.tag, Label: n.label})
		if scope.reports(n, depth) {
			out = c.checkElement(out, doc, n, trail)
		}
		if scope == scopeAll || depth < depthChild {
			for _, child := range n.children {
				visit(child, depth+1)
			}
		}
		trail = trail[:len(trail)-1]
	}
	visit(doc.root, depthRoot)
	return out
}

func (c *checker) checkElement(out []Finding, doc *vDoc, n *vNode, trail []LocationElement) []Finding {
	loc := Location{File: doc.file, Line: n.line, Elements: slices.Clone(trail)}
	add := func(rule Rule, sev Severity, value, msg string, attrLoc *Location) {
		l := loc
		if attrLoc != nil {
			l = *attrLoc
		}
		out = append(out, Finding{Rule: rule, Severity: sev, Location: l, Value: value, Message: msg})
	}
	if n.rule == nil {
		add(RuleElementUnknown, SeverityWarning, "", "Unknown element", nil)
	} else {
		for _, a := range n.rule.attrs {
			v, present := n.attr(a.key)
			attrLoc := loc
			attrLoc.Attribute, attrLoc.AttributeName, attrLoc.AttributeType = a.key, a.name, a.typ
			for _, iss := range c.checkAttribute(doc, n, a, v, present) {
				add(iss.rule, iss.severity, v, iss.message, &attrLoc)
			}
		}
	}
	for _, a := range n.attrs {
		if n.rule != nil && n.rule.byKey[a.key] != nil {
			continue
		}
		attrLoc := loc
		attrLoc.Attribute, attrLoc.AttributeName, attrLoc.AttributeType = a.key, a.key, attrTypeUnknown
		add(RuleAttributeUnknown, SeverityWarning, a.value, "Unknown attribute", &attrLoc)
	}
	if n.rule != nil && n.rule.content != nil {
		for _, iss := range checkContent(n) {
			add(iss.rule, SeverityWarning, iss.value, iss.message, nil)
		}
	}
	return out
}

type issue struct {
	rule     Rule
	severity Severity
	value    string
	message  string
}

func checkContent(n *vNode) []issue {
	counts := map[string]int{}
	var order []string
	for _, child := range n.children {
		if counts[child.tag] == 0 {
			order = append(order, child.tag)
		}
		counts[child.tag]++
	}
	var out []issue
	for _, tag := range n.rule.contentTags {
		if least := n.rule.content[tag].min; least > 0 && counts[tag] < least {
			out = append(out, issue{rule: RuleContentMin, value: tag,
				message: fmt.Sprintf("Contains less than %d elements of %s", least, tag)})
		}
	}
	for _, tag := range order {
		rule, ok := n.rule.content[tag]
		switch {
		case !ok:
			out = append(out, issue{rule: RuleContentUnexpected, value: tag, message: "Unknown element: " + tag})
		case rule.max >= 0 && counts[tag] > rule.max:
			out = append(out, issue{rule: RuleContentMax, value: tag,
				message: fmt.Sprintf("Must not contain more than %d elements of %s", rule.max, tag)})
		}
	}
	return out
}

// Messages of IO-Tool's Java validator.
const (
	msgMissing  = "Missing attribute"
	msgInvalid  = "Invalid attribute type"
	msgRange    = "Attribute value out of range"
	msgTooLong  = "Attribute value is too long"
	msgFormat   = "Value format is invalid"
	msgLength   = "Attribute value has not the right length"
	maxDDIValue = 0xFFFE
)

// checkAttribute returns the findings of one attribute: at most one value
// error, then at most one value warning, then at most one reference error.
func (c *checker) checkAttribute(doc *vDoc, n *vNode, a *attributeRule, v string, present bool) []issue {
	if !present {
		if a.required {
			return []issue{{rule: RuleAttributeMissing, severity: SeverityError, message: msgMissing}}
		}
		return nil
	}
	// In a TLG header an empty attribute means that the value is in each
	// binary record.
	if v == "" && doc.section == RuleSectionLogData {
		return nil
	}
	out := checkValue(a, v)
	switch a.typ {
	case attrTypeIDRef:
		out = append(out, c.checkIDRef(a, v)...)
	case attrTypeOIDRef:
		out = append(out, c.checkOIDRef(n, a, v)...)
	}
	return out
}

func checkValue(a *attributeRule, v string) []issue {
	switch a.typ {
	case attrTypeString:
		return checkString(a, v)
	case attrTypeID, attrTypeIDRef:
		if !idPattern.MatchString(v) {
			return []issue{{rule: RuleAttributeFormat, severity: SeverityWarning, message: msgFormat}}
		}
	case attrTypeOID, attrTypeOIDRef, attrTypeLong, attrTypeUShort, attrTypeByte:
		x, ok := parseJavaInt(v, decimalBase, int32Bits)
		return checkNumber(a, float64(x), ok)
	case attrTypeULong:
		x, ok := parseJavaInt(v, decimalBase, int64Bits)
		return checkNumber(a, float64(x), ok)
	case attrTypeDouble, attrTypeDecimal:
		x, ok := parseJavaFloat(v)
		return checkNumber(a, x, ok)
	case attrTypeHex:
		return checkHex(a, v)
	case attrTypeDDI:
		return checkDDI(v)
	case attrTypeDateTime:
		if !validJavaDateTime(v) {
			return []issue{invalidIssue}
		}
	case attrTypeEnum:
		return checkEnum(a, v)
	}
	return nil
}

var invalidIssue = issue{rule: RuleAttributeInvalid, severity: SeverityError, message: msgInvalid}

func checkString(a *attributeRule, v string) []issue {
	n := javaLength(v)
	switch {
	case a.maxLength >= 0 && n > a.maxLength:
		return []issue{{rule: RuleAttributeTooLong, severity: SeverityWarning, message: msgTooLong}}
	case a.length >= 0 && n != a.length:
		return []issue{{rule: RuleAttributeLength, severity: SeverityWarning, message: msgLength}}
	}
	return nil
}

// checkNumber reports an unparsable number, or one outside the attribute's
// limits. NaN is within any limits, as in Java.
func checkNumber(a *attributeRule, x float64, ok bool) []issue {
	if !ok {
		return []issue{invalidIssue}
	}
	if x < a.min || x > a.max {
		return []issue{{rule: RuleAttributeRange, severity: SeverityWarning, message: msgRange}}
	}
	return nil
}

func checkHex(a *attributeRule, v string) []issue {
	size, ok := validJavaHex(v)
	if !ok {
		return []issue{invalidIssue}
	}
	if a.maxBytes >= 0 && size > a.maxBytes {
		return []issue{{rule: RuleAttributeTooLong, severity: SeverityWarning, message: msgTooLong}}
	}
	return nil
}

func checkDDI(v string) []issue {
	x, ok := parseJavaInt(v, hexBase, int32Bits)
	if !ok {
		return []issue{invalidIssue}
	}
	if x < 0 || x > maxDDIValue {
		return []issue{{rule: RuleAttributeRange, severity: SeverityError, message: msgRange}}
	}
	return nil
}

func checkEnum(a *attributeRule, v string) []issue {
	x, ok := parseJavaInt(v, decimalBase, int8Bits)
	if !ok {
		return []issue{invalidIssue}
	}
	if x < 0 {
		return []issue{{rule: RuleAttributeRange, severity: SeverityError, message: msgRange}}
	}
	if int(x) >= len(a.values) || a.values[x] == nil || *a.values[x] == "" {
		return []issue{{rule: RuleAttributeEnum, severity: SeverityError, message: fmt.Sprintf("Unknown token %d", x)}}
	}
	return nil
}

func (c *checker) checkIDRef(a *attributeRule, v string) []issue {
	targets := c.ids[v]
	if v == "" || len(targets) == 0 {
		return []issue{{rule: RuleReferenceUnresolved, severity: SeverityError,
			message: fmt.Sprintf("Couldn't find global reference '%s'", v)}}
	}
	return c.checkTarget(a, v, targets)
}

func (c *checker) checkOIDRef(n *vNode, a *attributeRule, v string) []issue {
	oid, ok := parseJavaInt(v, decimalBase, int32Bits)
	if ok {
		for p := n; p != nil; p = p.parent {
			if targets := p.oids[oid]; len(targets) > 0 {
				return c.checkTarget(a, v, targets)
			}
		}
	}
	// IO-Tool's Java validator names object ID 0 for an unparsable value.
	return []issue{{rule: RuleReferenceUnresolved, severity: SeverityError,
		message: fmt.Sprintf("Couldn't find object reference '%d'", oid)}}
}

func (c *checker) checkTarget(a *attributeRule, v string, targets []*vNode) []issue {
	if c.ioTool || len(a.refs) == 0 {
		return nil
	}
	for _, t := range targets {
		if slices.Contains(a.refs, t.tag) {
			return nil
		}
	}
	return []issue{{rule: RuleReferenceTarget, severity: SeverityError,
		message: fmt.Sprintf("Reference '%s' points to %s, expected %s", v, targets[0].tag, strings.Join(a.refs, " or "))}}
}

// setValidator validates a whole transfer set.
type setValidator struct {
	rs   *RuleSet
	fsys fs.FS
	opts validateOptions
	set  *TaskDataSet
}

// validationStep is a validated file, or a finding about a file that could
// not be validated, in report order.
type validationStep struct {
	doc     *vDoc
	scope   checkScope
	finding *Finding
}

func newSetValidator(rs *RuleSet, fsys fs.FS, o validateOptions) *setValidator {
	s := &TaskDataSet{fsys: fsys, byName: map[string][]string{}, budget: -1}
	if o.maxXMLBytes > 0 {
		s.budget = o.maxXMLBytes
	}
	return &setValidator{rs: rs, fsys: fsys, opts: o, set: s}
}

func (v *setValidator) run() ([]Finding, error) {
	if err := v.set.index(); err != nil {
		return nil, err
	}
	if err := v.set.locateTaskData(); err != nil {
		return []Finding{fileMissing(TaskDataFilename, SeverityFatal)}, nil
	}
	td, step, err := v.parse(v.set.TaskDataPath, RuleSectionTaskData, SeverityFatal)
	if err != nil || td == nil {
		if err != nil {
			return nil, err
		}
		return []Finding{*step.finding}, nil
	}
	taskDataScope, externalScope := scopeAll, scopeAll
	if v.opts.ioToolScope {
		taskDataScope, externalScope = scopeRootAndChildren, scopeChildrenOfRoot
	}
	steps := []validationStep{{doc: td, scope: taskDataScope}}

	docs, more, err := v.companions(td.root, tagExternalFileReference, ".XML", RuleSectionTaskData, SeverityFatal, externalScope)
	if err != nil {
		return nil, err
	}
	steps = append(steps, more...)
	if !v.opts.ioToolScope {
		more, err = v.fullScopeFiles(td, docs)
		if err != nil {
			return nil, err
		}
		steps = append(steps, more...)
	}

	c := newChecker(v.rs, v.opts.ioToolScope)
	for _, s := range steps {
		if s.doc != nil {
			c.register(s.doc)
		}
	}
	var out []Finding
	for _, s := range steps {
		if s.finding != nil {
			out = append(out, *s.finding)
			continue
		}
		out = append(out, c.check(s.doc, s.scope)...)
	}
	return out, nil
}

// fullScopeFiles parses LINKLIST.XML and the TLG headers of the tasks in
// TASKDATA.XML and the external files.
func (v *setValidator) fullScopeFiles(td *vDoc, externals []*vDoc) ([]validationStep, error) {
	steps, err := v.linkList(td)
	if err != nil {
		return nil, err
	}
	for _, d := range append([]*vDoc{td}, externals...) {
		for _, task := range d.root.children {
			if task.tag != tagTask {
				continue
			}
			_, more, err := v.companions(task, tagTimeLog, ".XML", RuleSectionLogData, SeverityError, scopeAll)
			if err != nil {
				return nil, err
			}
			steps = append(steps, more...)
		}
	}
	return steps, nil
}

// companions parses the files that the children with the given tag name in
// their A attribute, each file once, in document order.
func (v *setValidator) companions(parent *vNode, tag, ext string, section RuleSection, sev Severity,
	scope checkScope,
) ([]*vDoc, []validationStep, error) {
	var docs []*vDoc
	var steps []validationStep
	seen := map[string]bool{}
	for _, child := range parent.children {
		if child.tag != tag {
			continue
		}
		base, _ := child.attr("A")
		p, ok := v.set.resolve(base + ext)
		if !ok {
			f := fileMissing(base+ext, sev)
			steps = append(steps, validationStep{finding: &f})
			continue
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		doc, step, err := v.parse(p, section, sev)
		if err != nil {
			return nil, nil, err
		}
		if doc != nil {
			docs = append(docs, doc)
			step.scope = scope
		}
		steps = append(steps, step)
	}
	return docs, steps, nil
}

func (v *setValidator) linkList(td *vDoc) ([]validationStep, error) {
	announced := slices.ContainsFunc(td.root.children, func(n *vNode) bool {
		name, _ := n.attr("A")
		return n.tag == tagAttachedFile && strings.EqualFold(name, LinkListFilename)
	})
	p, ok := v.set.resolve(LinkListFilename)
	if ok && !announced && path.Dir(p) != v.set.dir {
		ok = false
	}
	if !ok {
		if announced {
			f := fileMissing(LinkListFilename, SeverityError)
			return []validationStep{{finding: &f}}, nil
		}
		return nil, nil
	}
	_, step, err := v.parse(p, RuleSectionLinkList, SeverityError)
	if err != nil {
		return nil, err
	}
	return []validationStep{step}, nil
}

// parse reads one XML file of the set. A file that is not well-formed
// yields a step with a finding of severity sev.
func (v *setValidator) parse(name string, section RuleSection, sev Severity) (*vDoc, validationStep, error) {
	f, err := v.fsys.Open(name)
	if err != nil {
		return nil, validationStep{}, fmt.Errorf("%w: %w", ErrReadingFile, err)
	}
	defer f.Close()
	var r io.Reader = f
	if v.set.budget >= 0 {
		r = &budgetReader{r: f, remaining: &v.set.budget}
	}
	doc, finding, err := parseValidationDoc(v.rs, section, name, r)
	if err != nil {
		return nil, validationStep{}, err
	}
	if doc == nil {
		finding.Severity = sev
		return nil, validationStep{finding: &finding}, nil
	}
	return doc, validationStep{doc: doc}, nil
}

func fileMissing(name string, sev Severity) Finding {
	return Finding{
		Rule:     RuleFileMissing,
		Severity: sev,
		Location: Location{File: name},
		Value:    name,
		Message:  "Couldn't find " + name,
	}
}
