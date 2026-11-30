# Custom questions

Drop hand-written `*.yaml` files here (any name). The importer never touches
this directory. Same format as `../opentdb/`:

```yaml
- question: "What does our team call the Friday deploy freeze?"
  answer: "Code Red Friday"
  tags: ["office", "trivia"]      # first tag is the category; new ones appear in the host picker
  # optional:
  # difficulty: easy                  # easy | medium | hard; hosts will be able to filter on it
  # options: ["Code Red Friday", "Freeze Day", "No-Deploy Fri"]   # must include the answer
  # hints: ["Starts with 'Code'"]
```

Bad files (empty question/answer, answer missing from `options`, invalid YAML)
stop the server at startup with the file name.
