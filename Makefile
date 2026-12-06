.PHONY: frontend-build clean tree-bootstrap tree-teardown

frontend-build:
	npm --prefix frontend run build

clean: tree-teardown

tree-bootstrap:
	@./scripts/tree-bootstrap.sh

tree-teardown:
	@./scripts/tree-teardown.sh
