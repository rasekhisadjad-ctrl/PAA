package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func assistantWords(value string) string {
	return strings.Join(strings.Fields(assistantWordNormalizer.Replace(strings.ToLower(value))), " ")
}

var assistantWordNormalizer = strings.NewReplacer("ي", "ی", "ك", "ک", "\u200c", " ", "۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9", "؟", " ", "?", " ", "،", " ", ",", " ", ":", " ")

var assistantLegacyAnalysis = regexp.MustCompile(`(?i)(?:تحلیل|analysis)\s*#?\s*([0-9]+)`)
var assistantIDTitle = regexp.MustCompile(`(?i)^(?:تحلیل|analysis|run)\s*#?\s*[0-9]+$`)

func assistantAnalysisTitle(r AnalysisRun, documents map[int]string) string {
	for _, title := range []string{r.SelectedServiceTitle, pstr(r.Analysis, "documentTitle", "sourceUseCaseTitle"), documents[r.APIDocSourceID]} {
		title = strings.TrimSpace(title)
		if title != "" && !assistantIDTitle.MatchString(assistantWords(title)) {
			return title
		}
	}
	return "تحلیل بدون عنوان ثبت‌شده"
}

func assistantTeamTitle(t Team) string {
	if title := strings.TrimSpace(t.TitleFa); title != "" {
		return title
	}
	return t.Name
}

func (a *App) assistantWorkspaceAnswer(u *User, prompt string, refs []assistantResource, locales ...string) (string, bool) {
	english := len(locales) > 0 && locales[0] == "en"
	label := func(fa, en string) string {
		if english {
			return en
		}
		return fa
	}
	q := assistantWords(prompt)
	has := func(words ...string) bool {
		for _, word := range words {
			if strings.Contains(q, word) {
				return true
			}
		}
		return false
	}
	isSwaggerCount := has("چند", "تعداد", "how many") && has("تیم", "team") && has("سوگر", "سوئگر", "سواگر", "سوایگر", "swagger")
	isMenuList := has("منو", "menu") && has("تیم", "team")
	isLatest := has("آخرین", "جدیدترین", "اخیر", "latest", "most recent")
	legacy := assistantLegacyAnalysis.FindStringSubmatch(q)
	if !isSwaggerCount && !isMenuList && !(has("تحلیل", "analysis", "analyses") && (isLatest || len(legacy) > 0 || has("تیم", "team", "در دسترس", "ناموفق", "چه تحلیل", "analyses"))) {
		return "", false
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	teams := map[int]Team{}
	matching := map[int]bool{}
	matchedTeam := false
	for _, t := range a.store.state.Teams {
		if t.Archived || (u.WorkspaceMode == "team" && t.ID != u.WorkspaceTeamID) || !a.store.hasTeamAccessLocked(u.ID, u.Role, t.ID) {
			continue
		}
		teams[t.ID] = t
		match := false
		for _, name := range []string{t.Name, t.TitleFa} {
			name = assistantWords(name)
			if name != "" && (strings.Contains(" "+q+" ", " "+name+" ") || (has("کارت") && strings.Contains(name, "کارت"))) {
				match = true
			}
		}
		for _, ref := range refs {
			if ref.Kind == "team" && ref.ID == strconv.Itoa(t.ID) {
				match = true
			}
		}
		if match {
			matching[t.ID] = true
			matchedTeam = true
		}
	}
	if isSwaggerCount {
		hasSwagger := map[int]bool{}
		for _, v := range a.store.state.Swagger {
			hasSwagger[v.TeamID] = true
		}
		for _, src := range a.store.state.SwaggerMonitorSources {
			if !src.Archived {
				hasSwagger[src.TeamID] = true
			}
		}
		names := []string{}
		for id, t := range teams {
			if hasSwagger[id] {
				names = append(names, assistantTeamTitle(t))
			}
		}
		sort.Strings(names)
		answer := fmt.Sprintf(label("**%d تیم** در محدودهٔ دسترسی فعلی Swagger ثبت‌شده دارند.", "Teams with registered Swagger in your current scope: **%d**."), len(names))
		if len(names) > 0 {
			answer += "\n\n" + strings.Join(names, label("، ", ", "))
		}
		return answer, true
	}
	if has("تیم", "team") && !matchedTeam && len(legacy) == 0 && !isLatest {
		return label("نام تیم را دقیق‌تر بنویسید یا تیم را از «افزودن منبع» انتخاب کنید.", "Enter the exact team name or select a team from Add resource."), true
	}
	if isMenuList {
		var menus []string
		for _, b := range a.store.state.Businesses {
			if matching[b.TeamID] && (b.NodeType == "MENU" || b.NodeType == "SUBMENU") && b.Status != "ARCHIVED" {
				menus = append(menus, "- "+b.Name+" · "+assistantTeamTitle(teams[b.TeamID]))
			}
		}
		if len(menus) == 0 {
			return label("برای تیم انتخاب‌شده منو یا زیرمنوی ثبت‌شده‌ای پیدا نشد.", "No menus or submenus were found for the selected team."), true
		}
		sort.Strings(menus)
		return strings.Join(menus[:min(len(menus), 50)], "\n"), true
	}
	docs := map[int]string{}
	for _, d := range a.store.state.Sources {
		docs[d.ID] = strings.TrimSuffix(d.Filename, filepath.Ext(d.Filename))
	}
	rows := []AnalysisRun{}
	requestedID := 0
	if len(legacy) > 0 {
		requestedID, _ = strconv.Atoi(legacy[1])
	}
	for _, run := range a.store.state.Runs {
		if _, ok := teams[run.TeamID]; !ok || run.Archived || !a.workspaceRunAllowed(u, run) || (matchedTeam && !matching[run.TeamID]) {
			continue
		}
		if requestedID > 0 && run.ID != requestedID {
			continue
		}
		if has("ناموفق", "failed") && run.Status != "FAILED" {
			continue
		}
		rows = append(rows, run)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].CreatedAt != rows[j].CreatedAt {
			return rows[i].CreatedAt > rows[j].CreatedAt
		}
		return rows[i].ID > rows[j].ID
	})
	if len(rows) == 0 {
		return label("در فضای کاری فعلی تحلیل قابل دسترسی مطابق این درخواست پیدا نشد.", "No matching analysis was found in the current workspace."), true
	}
	if isLatest || requestedID > 0 {
		rows = rows[:1]
	}
	var out strings.Builder
	for _, run := range rows[:min(len(rows), 25)] {
		title := assistantAnalysisTitle(run, docs)
		fmt.Fprintf(&out, "- [%s](/analysis/%d) · %s · %s\n", strings.NewReplacer("[", "［", "]", "］", "\n", " ").Replace(title), run.ID, assistantTeamTitle(teams[run.TeamID]), label(assistantAnalysisStatus(run.Status), strings.ReplaceAll(run.Status, "_", " ")))
	}
	if len(rows) > 25 {
		fmt.Fprintf(&out, label("\n%d مورد دیگر در این فهرست وجود دارد.", "\nAdditional results: %d."), len(rows)-25)
	}
	return strings.TrimSpace(out.String()), true
}

func assistantAnalysisStatus(status string) string {
	switch status {
	case "COMPLETED":
		return "تکمیل‌شده"
	case "FAILED":
		return "ناموفق"
	case "RUNNING":
		return "در حال اجرا"
	case "PENDING", "QUEUED":
		return "در انتظار اجرا"
	}
	return status
}
