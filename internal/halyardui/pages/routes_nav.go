package pages

// navRoutes are the routes of the shell, side page, lists, kanbans, search,
// inbox, piles and next action.
func navRoutes() []Route {
	return []Route{
		{Pattern: "_side", Build: buildSide},
		{Pattern: "about", Build: buildAbout},
		{Pattern: "list/{id}", Build: buildList},
		{Pattern: "kanban/{id}", Build: buildKanban},
		{Pattern: "search", Build: buildSearch},
		{Pattern: "inbox", Build: buildInbox},
		{Pattern: "pile/{id}", Build: buildPile},
	}
}
