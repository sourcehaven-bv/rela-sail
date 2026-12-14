package pages

// viewRoutes are the routes of gantts, calendars, grids, sankeys,
// dashboards, documents, page tabs, flows, admin pages and settings.
func viewRoutes() []Route {
	return []Route{
		{Pattern: "gantt/{id}", Build: buildGantt},
		{Pattern: "calendar/{id}", Build: buildCalendar},
		{Pattern: "grid/{id}", Build: buildGrid},
		{Pattern: "sankey/{id}", Build: buildSankey},
		{Pattern: "dashboard", Build: buildDashboard},
		{Pattern: "dashboard/{id}", Build: buildDashboard},
		{Pattern: "document/{id}", Build: buildDocument},
		{Pattern: "document/{id}/{entity}", Build: buildDocument},
		{Pattern: "p/{id}", Build: buildTabs},
		{Pattern: "p/{id}/...", Build: buildTabs},
		{Pattern: "screen/{id}", Build: buildScreen},
		{Pattern: "screen/{id}/...", Build: buildScreen},
	}
}
