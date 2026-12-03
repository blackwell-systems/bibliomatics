module github.com/blackwell-systems/bibliomatics/studies/knowledge-graph

go 1.23

require (
	github.com/blackwell-systems/bibliomatics v0.0.0
	github.com/blackwell-systems/gcf-go v0.0.0
)

replace github.com/blackwell-systems/bibliomatics => ../..
replace github.com/blackwell-systems/gcf-go => ./.upstream/gcf-go
