package wxart

const ChannelName = "wxart"

var ModelList = []string{
	"grok-imagine-video-1.5-preview-t",
	"grok-video-3-t",
	"omni-flash-t",
	"veo3.1-t",
	"veo3.1-fast-t",
	"veo3.1-pre-t",
}

var supportedResolutions = map[string]map[string]bool{
	"grok-imagine-video-1.5-preview-t": {"480p": true, "720p": true},
	"grok-video-3-t":                   {"480p": true, "720p": true},
	"omni-flash-t":                     {"720p": true, "1080p": true, "4k": true},
	"veo3.1-t":                         {"720p": true, "1080p": true, "4k": true},
	"veo3.1-fast-t":                    {"720p": true, "1080p": true, "4k": true},
	"veo3.1-pre-t":                     {"720p": true, "1080p": true, "4k": true},
}
