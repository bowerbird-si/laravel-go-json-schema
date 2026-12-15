// Package laraveljsonschema integrates JSON Schema validation with Laravel for Go.
// Register [New] in laravel.Options.Packages, then use [Rule] or [RuleRef] on
// form fields. The application validator is also available through [From].
// External schema retrieval requires an explicitly configured [Config.Retriever].
package laraveljsonschema
