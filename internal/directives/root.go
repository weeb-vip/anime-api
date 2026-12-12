package directives

import "github.com/weeb-vip/anime-api/graph/generated"

func GetDirectives() generated.DirectiveRoot {
	return generated.DirectiveRoot{HasRole: HasRole}
}
