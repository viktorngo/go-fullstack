package main

import "github.com/go-kratos/kratos-layout/cmd/server/components/spa"

func init() {
	for _, name := range []string{"frontend", "frontend-react", "frontend-vue"} {
		modes[name] = spa.Mode("web/"+name+"/dist", newApp)
	}
}
