package main

func buildServiceDOCXBody(a map[string]any, s map[string]any) string { return confluenceDOCXBody(a, s) }
func servicePageHTMLQuality(a map[string]any, s map[string]any, baseDirs ...string) string {
	dir := ""
	if len(baseDirs) > 0 {
		dir = baseDirs[0]
	}
	return confluenceServiceHTML(a, s, dir)
}
