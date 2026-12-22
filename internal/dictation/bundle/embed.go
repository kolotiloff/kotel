//go:build kotel_whisper && (linux || windows)

package bundle

import _ "embed"

//go:embed staging/whisper.payload
var binary []byte

//go:embed staging/LICENSE
var notice []byte

func init() { payload, license = binary, notice }
