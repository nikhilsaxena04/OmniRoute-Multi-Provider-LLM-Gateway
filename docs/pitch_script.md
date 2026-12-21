# OmniRoute design engineering speaker notes

[Open the nine-page product guide](omniroute-case-study.pdf)

The launch film follows a request through OmniRoute. The case study explains how a visitor can tell what happened to it.

## One-minute walkthrough

I built a Go gateway, but the first dashboard gave people a reason to doubt it. It showed latency before anyone sent a request, and one visitor could take a provider offline for everyone.

I started with the empty state. A dash means we haven’t measured anything yet. Once a request comes in, the route lights up. You can rephrase a question and see where the cache answered it, or trip a circuit and see which provider took over.

That interaction shaped the backend. I put the embedder inside the binary so the first cache hit works without a key. I also scoped the demo to each browser so people could experiment independently.

The same status labels and tokens carry across both themes. I checked the mobile layouts at two widths and tested concurrent sessions before shipping.

## Slide notes

1. **Product and role.** Follow the green cache trace on the desktop and the matching response on mobile. I worked across the interface, Go gateway and QA.
2. **UX teardown.** Compare the old latency column with the blank metrics on a new session. A missing measurement and a measured zero mean different things.
3. **Design system.** Switch from Obsidian to Daylight without changing what each state means. Icons and labels carry the meaning alongside color. Fixed-width numerals keep the columns still.
4. **Interaction.** Trace a paraphrase to the cache, then compare two responses. A quick answer is useful only if the answer itself holds up.
5. **Architecture.** The backup can finish the original request. The local embedder lets visitors try semantic matching before configuring a provider.
6. **Isolation.** The amber banner identifies whose session changed. Another visitor can keep using that same provider.
7. **Developer experience.** Point out the Python base URL and connection probe, then the Daylight phone view. The checks cover concurrency, responsive layouts and contrast.
8. **Close.** Run `make demo` locally or [open the playground](https://omniroute.cohire.works). [My portfolio](https://nikhil.cohire.works) has more of my work.
