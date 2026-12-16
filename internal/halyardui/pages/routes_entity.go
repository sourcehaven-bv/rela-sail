package pages

// entityRoutes are the routes of entity pages, forms, quick entry,
// comments and action extras.
func entityRoutes() []Route {
	return []Route{
		{Pattern: "entity/{type}/{id}/channels", Build: buildChannels},
		{Pattern: "entity/{type}/{id}", Build: buildEntity},
		{Pattern: "entity/{type}/{id}/comments", Build: buildComments},
		{Pattern: "deleted/{type}/{id}", Build: buildDeleted},
		{Pattern: "help/{type}", Build: buildHelp},
		{Pattern: "review/{token}", Build: buildReview},
		{Pattern: "convert/{name}/{type}/{id}", Build: buildConvert, Task: true},
		{Pattern: "form/{id}", Build: buildForm, Task: true},
		{Pattern: "form/{id}/{entity}", Build: buildForm, Task: true},
		{Pattern: "new/{type}", Build: buildForm, Task: true},
		{Pattern: "edit/{type}/{entity}", Build: buildForm, Task: true},
		{Pattern: "quick", Build: buildQuick},
		{Pattern: "pick/{type}", Build: buildPick},
		{Pattern: "mention", Build: buildMention},
		{Pattern: actRoute, Build: buildActForm, Task: true},
	}
}
