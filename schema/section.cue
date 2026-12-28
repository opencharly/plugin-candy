package schema

import "github.com/opencharly/spec/schema"

// #CandySection — how this machine builds, in the section `candy` of the local document (D-STORE-15).
#CandySection: {
	action_concurrency?:       schema.#Count | "auto" // how many actions of one build run at once; `auto` is the host's CPU count, at most `action_concurrency_limit`
	action_concurrency_limit?: schema.#Count          // the ceiling `auto` takes
}
