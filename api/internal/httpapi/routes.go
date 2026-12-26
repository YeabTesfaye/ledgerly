package httpapi

import "net/http"

// Access is who may call a route.
type Access int

// Access levels. Member and Owner routes must contain {householdID}.
const (
	Public Access = iota
	Authenticated
	Member
	Owner
)

// Route describes one endpoint. Keeping them in a table means authorization is
// declared next to the path, and tests can loop over every route to prove that
// outsiders are refused and that the OpenAPI file is complete.
type Route struct {
	Method  string
	Path    string
	Access  Access
	Limited bool // subject to rate limiting
	handler handlerFunc
}

// Routes lists every endpoint the API serves.
func Routes() []Route { return (&Server{}).routes() }

func (s *Server) routes() []Route {
	const h = "/v1/households/{householdID}"
	get, post, put, patch, del := http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete

	return []Route{
		{Method: get, Path: "/v1/health", Access: Public, handler: s.health},

		{Method: post, Path: "/v1/auth/register", Access: Public, Limited: true, handler: s.register},
		{Method: post, Path: "/v1/auth/login", Access: Public, Limited: true, handler: s.login},
		{Method: post, Path: "/v1/auth/refresh", Access: Public, Limited: true, handler: s.refresh},
		{Method: post, Path: "/v1/auth/logout", Access: Public, Limited: true, handler: s.logout},
		{Method: post, Path: "/v1/auth/logout-all", Access: Authenticated, Limited: true, handler: s.logoutAll},
		{Method: get, Path: "/v1/auth/me", Access: Authenticated, handler: s.me},

		{Method: post, Path: "/v1/households", Access: Authenticated, handler: s.createHousehold},
		{Method: get, Path: "/v1/households", Access: Authenticated, handler: s.listHouseholds},
		{Method: get, Path: h, Access: Member, handler: s.getHousehold},
		{Method: patch, Path: h, Access: Owner, handler: s.renameHousehold},
		{Method: del, Path: h, Access: Owner, handler: s.deleteHousehold},

		{Method: post, Path: h + "/invites", Access: Owner, Limited: true, handler: s.createInvite},
		{Method: get, Path: h + "/invites", Access: Owner, handler: s.listInvites},
		{Method: del, Path: h + "/invites/{inviteID}", Access: Owner, handler: s.revokeInvite},
		{Method: post, Path: "/v1/invites/accept", Access: Authenticated, Limited: true, handler: s.acceptInvite},

		{Method: get, Path: h + "/members", Access: Member, handler: s.listMembers},
		{Method: patch, Path: h + "/members/{userID}", Access: Owner, handler: s.changeRole},
		{Method: del, Path: h + "/members/{userID}", Access: Owner, handler: s.removeMember},
		{Method: post, Path: h + "/leave", Access: Member, handler: s.leaveHousehold},

		{Method: post, Path: h + "/expenses", Access: Member, handler: s.createExpense},
		{Method: get, Path: h + "/expenses", Access: Member, handler: s.listExpenses},
		{Method: get, Path: h + "/expenses/{expenseID}", Access: Member, handler: s.getExpense},
		{Method: put, Path: h + "/expenses/{expenseID}", Access: Member, handler: s.updateExpense},
		{Method: del, Path: h + "/expenses/{expenseID}", Access: Member, handler: s.deleteExpense},

		{Method: get, Path: h + "/balances", Access: Member, handler: s.getBalances},
		{Method: get, Path: h + "/settlements", Access: Member, handler: s.listSettlements},
		{Method: post, Path: h + "/settlements", Access: Member, handler: s.createSettlement},
	}
}
