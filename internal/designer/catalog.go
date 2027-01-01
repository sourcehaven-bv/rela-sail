//go:build sqlite

package designer

import (
	"maps"
	"slices"
	"strings"
)

// Definitions are shared by the Halyard forms and the on-device assistant.
// A collection is a map of named definitions, a sequence, or one object.
// Unspecified nested options remain editable through the same tree.
type feature struct {
	group, root, key, title, shape, fields, example string
}

var catalog = []feature{
	{"Model", "schema", "description", "Schema description", "scalar", "", ""},
	{"Model", "schema", "iri", "Vocabulary IRI", "scalar", "", ""},
	{"Model", "schema", "namespace", "Namespace", "scalar", "", ""},
	{"Model", "schema", "default_world", "Default world", "scalar", "", ""},
	{"Model", "schema", "includes", "Included schemas", "list", "", ""},

	{"Model", "schema", "entities", "Entity types", "map", "label label_plural description display_property id_type id_prefix id_caps notice color border_color abstract? extends aliases+ properties+ faces+ query_scopes+", "{label: Book, properties: {title: {type: string}}}"},
	{"Model", "schema", "types", "Reusable types and transitions", "map", "description values+ labels+ descriptions+ default initial transitions+ validations+", "{values: [todo, done]}"},
	{"Model", "schema", "relations", "Relationships", "map", "label description from+ to+ inverse+ min_outgoing# max_outgoing# min_incoming# max_incoming# symmetric? orderable owning? within+ scope+ properties+ content+ on_change+", "{from: [book], to: [writer], label: Author}"},
	{"Model", "schema", "validations", "Validation rules", "list", "name description entity_type@entity severity enforce when+ then+ when_condition then_condition faces+ per content+ relations+", "{name: required_title, entity_type: book, then: ['title!=']}"},
	{"Model", "schema", "worlds", "Worlds and visibility", "map", "label hidden? select+ overrides+ otherwise+ edits+ create+ primary_for+ banner+ messages+ on_absent+", ""},
	{"Model", "schema", "copies", "Copy rules", "map", "from to fields+ relations+ guard+ on_success+", ""},
	{"Model", "schema", "conversions", "Conversions", "map", "from to label fields+ relations+ guard+ on_success+", ""},
	{"Model", "schema", "task_item_conversions", "Task conversions", "map", "from to label relation+ face item fields+", ""},
	{"Model", "schema", "records", "Record stores", "map", "label description owner fields+ retention ledger+ mutable? permissions+", ""},
	{"Model", "schema", "piles", "Pile definitions", "map", "name icon on_repeat read_state? auto_read clear_read_after expire_after reasons+", ""},
	{"Model", "schema", "comments", "Comments", "object", "enabled? on+", ""},
	{"Model", "schema", "attachments", "Attachments", "object", "allow+ scan_cmd+", ""},
	{"Model", "schema", "proposals", "Proposal lifetimes", "object", "open_for submitted_for", ""},
	{"Views", "app", "forms", "Forms", "map", "title entity_type@entity description mode body? fields+ relations+ steps+ side_panel+", "{title: Book, entity_type: book, fields: [{property: title}]}"},
	{"Views", "app", "lists", "Lists", "map", "title entity_type@entity description empty_message create_form@forms edit_form@forms detail_view columns+ sort+ group_by+ filters+ filter_controls+ query_scope condition page_size# actions+ toolbar_actions+", "{title: Books, entity_type: book, columns: [{property: title}]}"},
	{"Views", "app", "kanbans", "Kanban boards", "map", "title entity_type@entity column_property columns+ columns_from+ card+ create_form@forms edit_form@forms filters+ condition layout+ actions+", "{title: Board, entity_type: task, column_property: status, columns: [{value: todo}, {value: done}], card: {title: title}}"},
	{"Views", "app", "calendars", "Calendars", "map", "title default_view week_start sources+ event+ day_start+ day_end+ max_events_per_day# create_form@forms edit_form@forms filter_controls+", "{title: Schedule, sources: [{entity_type: task, date: due, summary: title}]}"},
	{"Views", "app", "gantts", "Gantt timelines", "map", "title hierarchy+ sources+ default_depth# max_depth# max_nodes# multi_parent on_cycle tooltip+ filter_controls+", "{title: Timeline, hierarchy: [contains], sources: {task: {start: start, end: due}}}"},
	{"Views", "app", "sankeys", "Sankey diagrams", "map", "title columns+ edges+ types+ max_nodes#", "{title: Flow, columns: [[book], [writer]], edges: [author]}"},
	{"Views", "app", "grids", "Grids", "map", "title records value owners row_field", ""},
	{"Views", "app", "dashboards", "Dashboards", "map", "title description cards+ entity_type@entity suggestions+ validation+", "{title: Overview, cards: [{title: All, display: count, list: books}]}"},
	{"Views", "app", "dashboard", "Default dashboard", "object", "title description cards+", ""},
	{"Views", "app", "queries", "Queries", "map", "entity_type@entity entity_types+ where+ filters+ query_scope sort+ marks+ params+ facets+ anchors+", "{entity_type: book}"},
	{"Views", "app", "views", "Detail views", "map", "title entry+ traverse+ sections+ suggestions+", ""},
	{"Views", "app", "entity_views", "Entity defaults", "map", "detail_view duplicate+ mentioned_by_panel? mentioned_by_hide_id? change_log+", ""},
	{"Views", "app", "pages", "Tabbed pages", "map", "tabs+ mode suggestions+ assign+", "{tabs: [{id: all, label: All, display: count, list: books}]}"},
	{"Views", "app", "documents", "Documents", "map", "title entity_type@entity permission capabilities+ command+ script", ""},
	{"Navigation", "app", "spaces", "Spaces and home", "list", "id label short_label icon permission primary_for+ home+ navigation+ builtins+ create+ after_create+ quick_create+ entity_panels+", "{id: work, label: Work, home: {list: books}, navigation: [{label: Books, list: books}]}"},
	{"Navigation", "app", "navigation", "Global navigation", "list", navFields, "{label: Books, list: books}"},
	{"Navigation", "app", "builtins", "Built-in destinations", "object", "analysis+", "{analysis: {hidden: true}}"},
	{"Navigation", "app", "header_buttons", "Header buttons", "object", "history+ add_to_pile+", ""},
	{"Navigation", "app", "list_buttons", "List buttons", "object", "add_to_pile+", ""},
	{"Navigation", "app", "entity_panels", "Record panels", "object", "flow_runs+", ""},
	{"Navigation", "app", "next_actions", "Next actions", "map", "label band context query+", ""},
	{"Navigation", "app", "next_action_bands", "Action bands", "list", "id label prominence", ""},
	{"Navigation", "app", "next_action_surfaces", "Action placement", "object", "", ""},
	{"Appearance", "app", "app", "Language and defaults", "object", "description language languages+ time_zone logo default_world world_switcher+ max_attachment_bytes# disable_custom_injection?", ""},
	{"Appearance", "app", "palette", "Color palette", "object", "base surface accent text success error warning info badges+ colors+ dark+", ""},
	{"Appearance", "app", "styles", "Styles", "map", "", ""},
	{"Appearance", "app", "channels", "Channel presentation", "map", "messages+ session+ placement+", ""},
	{"Appearance", "app", "account", "Account", "object", "sign_out account switch_org contact contact_email suspended_text archived_text read_only_text admin+ avatar_property", ""},
	{"Appearance", "app", "piles", "Pile behavior", "object", "actions+ export+ toggles+", ""},
	{"Appearance", "app", "relation_toggles", "Relationship toggles", "map", "relation label label_active icon icon_active entity_types+", ""},
	{"Sail", "sail", "creation", "Default creation style", "scalar", "", ""},
	{"Sail", "sail", "list_layout", "Default list layout", "scalar", "", ""},
	{"Sail", "sail", "lists", "List presentation", "map", "creation primary notes quick+ after_create layout density leading control on off symbol heading subtitle badges+ trailing preview thumbnail detail add_label listed_groups_only hide_checkboxes", ""},
	{"Sail", "sail", "requires", "Required Sail version", "scalar", "", ""},
	{"Sail", "sail", "types", "Icons, tones and facts", "map", "icon tones+ colors+ symbols+ relations+ facts+ detail+", "{icon: book, facts: [title]}"},
	{"Sail", "sail", "screens", "Screens and layouts", "map", "title for mode header layout+ tabs+ details+ show+ open facts+ badge replaces", ""},
	{"Sail", "sail", "groups", "Reusable areas", "map", "", ""},
	{"Sail", "sail", "agendas", "Agendas", "map", "date context tag", ""},
	{"Sail", "sail", "menu", "Menu", "list", "label screen icon weight", ""},
	{"Automation", "flows", "flows", "Workflows", "map", "label title subject initial states+ start+ deadline retention+ per_subject outside_edits+", ""},
	{"Automation", "flows", "triggers", "Triggers", "map", "on+ outputs+", ""},
	{"Automation", "flows", "hooks", "Hooks", "map", "", ""},
	{"Automation", "app", "actions", "Actions", "map", "label description key params+ confirm+ set+ assign available_on+ when permission capabilities+ request+ style+ order+ script", ""},
	{"Automation", "app", "commands", "Commands", "map", "label context available_on+ confirm env+ auto_open+ permission script", ""},
	{"Automation", "app", "webhooks", "Webhooks", "map", "description find+ create_if_missing+ then+ respond+ headers+ markdown+ max_body_bytes#", ""},
	{"Automation", "schema", "transforms", "Transforms", "map", "from command+ produces sandbox+", ""},
	{"Automation", "schema", "checkers", "Checkers", "map", "command+ format exit_codes+ timeout analyze?", ""},
	{"Publishing", "app", "feeds", "Feeds", "map", "meta+ sources+", ""},
	{"Publishing", "app", "caldav", "CalDAV", "object", "static+ dynamic+", ""},
	{"Publishing", "app", "git", "Git", "object", "", ""},
}

const navFields = "label icon list@lists dashboard@dashboards kanban@kanbans calendar@calendars gantt@gantts sankey@sankeys grid@grids page@pages document@documents action@actions permission items+"
const propertyFields = "label description type required? unique? list? values+ labels+ default+ format+ min# max# scale# display+ computed+ rollup+ sequence+ rows+ accept+ system sync+"

func lookup(path []string) *feature {
	if len(path) < 2 {
		return nil
	}
	for i, f := range catalog {
		if path[0] == f.root && path[1] == f.key {
			return &catalog[i]
		}
	}
	return nil
}

func (d design) roots() object {
	return object{"schema": d.schema, "app": d.app, "sail": obj(obj(d.app["ui"])["sail"]), "flows": d.flows}
}

func (d design) options(kind string) []string {
	if kind == "entity" {
		return slices.Sorted(maps.Keys(obj(d.schema["entities"])))
	}
	return slices.Sorted(maps.Keys(obj(d.app[kind])))
}

func title(key string) string {
	s := strings.ReplaceAll(key, "_", " ")
	if s == "" {
		return "Value"
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func sortedKeys(m object) []string {
	if len(m) == 0 {
		return []string{}
	}
	return slices.Sorted(maps.Keys(m))
}
func (d design) features() []object {
	var out []object
	for _, f := range catalog {
		path := []string{f.root, f.key}
		v, _ := d.resolve(path)
		out = append(out, object{"path": path, "title": f.title, "group": f.group, "fields": f.fields, "example": f.example, "shape": f.shape, "keys": sortedKeys(obj(v))})
	}
	templates := object{}
	for _, entity := range d.options("entity") {
		if designKey.MatchString(entity) {
			templates[entity] = scriptStarter(entity)
		}
	}
	out = append(out, object{"path": []string{"scripts", "forms"}, "title": "Lua form scripts", "group": "Automation", "shape": "map", "keys": sortedKeys(templates), "fields": "", "example": "", "templates": templates})
	return out
}
