package script

// RecruitLister is implemented by a host that holds unit\recruit.res:
// search_recruit_list_by_code (0x65B7C0 -> 0x4CAD00) returns the 1-based
// list id whose Code matches case-insensitively, 0 when none.
type RecruitLister interface {
	RecruitListID(code string) int
}
