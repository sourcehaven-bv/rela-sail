package pages

import (
	"slices"

	"github.com/Sourcehaven-BV/rela/pkg/uihost/uiconf"
	"github.com/vloothuis-lieuwes/halyard-components/go/vocab"
	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
)

func cardKey(f uiconf.KanbanCardField) string {
	switch {
	case f.Comments:
		return "comments"
	case f.Relation != "":
		return f.Relation
	default:
		return f.Property
	}
}

// Only move unambiguous fields. Keep the ordinary layout when the board
// changed underneath the presentation settings.
func footerOrder(fields []uiconf.KanbanCardField, names []string) []int {
	if len(names) == 0 {
		return nil
	}
	order := make([]int, len(fields))
	for i, f := range fields {
		n := slices.Index(names, cardKey(f)) + 1
		if n > 0 && slices.Contains(order, n) {
			return nil
		}
		order[i] = n
	}
	for i := range names {
		if !slices.Contains(order, i+1) {
			return nil
		}
	}
	return order
}

func (lk *FieldLook) icon(key, icon string) {
	for i, l := range lk.Looks {
		if l.Key == key {
			lk.Looks[i].Icon = icon
			return
		}
	}
	lk.Looks = append(lk.Looks, vocab.Look{Key: key, Icon: icon})
}

func (kb *boardBuild) cardContent(e *rowEntity, vals Values) rec {
	b := kb.b
	style := kb.in.Sail.Board(b.id)
	card := rec{Fields: []baseline.Field{}, Thumb: vals.Thumb(b.typ, b.plural, e.ID, e.Properties)}
	if !style.HideCardIDs {
		card.Key = e.ID
	}
	var lk FieldLook
	order := footerOrder(b.board.CardFields, style.CardFooter)
	footer := make([]baseline.Field, len(style.CardFooter))
	for i, f := range b.board.CardFields {
		fld, ok := kb.cardField(e, f, vals, &lk)
		if !ok {
			continue
		}
		if !f.LabelShown() {
			fld.Label = ""
		}
		if order == nil || order[i] == 0 {
			if order != nil && f.Relation != "" && f.Property == "" && f.Display != "count" {
				for _, id := range e.Relations[cardRelationKey(f, b.schema)] {
					target := kb.included[id]
					marker := kb.in.Sail.Style(target.Type).Marker
					tag := vocab.Fieldtag{Field: fld.Field, Label: recordTitle(kb.in, target.Title, id)}
					if marker != "" && target.Properties[marker] != nil {
						tag.Color = vals.Swatch(target.Type, marker, target.Properties[marker])
					}
					lk.Tags = append(lk.Tags, tag)
				}
			}
			card.Fields = append(card.Fields, fld)
			continue
		}
		icon := "tag"
		switch {
		case f.Comments:
			if fld.Value == "0" {
				continue
			}
			icon = "message"
		case f.Relation != "" && f.Display == "count":
			icon = "checklist"
		case f.Relation != "":
			icon = "user"
			if card.Thumb == "" && style.CardAvatar != "" && f.Property == "" {
				card.Thumb = kb.personPhoto(e, f, style.CardAvatar)
			}
		case b.def.Properties[f.Property].Type == "date" || b.def.Properties[f.Property].Type == "datetime":
			icon = "calendar"
			today := viewToday()
			if date, ok := calendarDay(strProp(e.Properties[f.Property]), today.Location(), true); ok {
				fld.Value = shortDate(kb.in.Lang, date, today)
			}
		}
		if fld.Field == "" {
			fld.Field = cardKey(f)
		}
		lk.icon(fld.Field, icon)
		footer[order[i]-1] = fld
	}
	for _, fld := range footer {
		if fld.Value != "" {
			card.Fields = append(card.Fields, fld)
		}
	}
	card.look(lk)
	return card
}

// Only use files already present in the authorized included entity.
func (kb *boardBuild) personPhoto(e *rowEntity, f uiconf.KanbanCardField, prop string) string {
	ids := e.Relations[cardRelationKey(f, kb.b.schema)]
	if len(ids) != 1 {
		return ""
	}
	person, ok := kb.included[ids[0]]
	if !ok {
		return ""
	}
	def := kb.b.schema.Entities[person.Type]
	if def.Plural == "" || person.ID == "" || def.Properties[prop].Type != "file" {
		return ""
	}
	if file := firstFileName(person.Properties[prop]); file != "" {
		return AttachmentDownloadPath(def.Plural, person.ID, prop, file)
	}
	return ""
}
