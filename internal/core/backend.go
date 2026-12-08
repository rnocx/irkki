package core

func IsInjectedBackend(kind string) bool {
	return kind == "injected-api"
}
