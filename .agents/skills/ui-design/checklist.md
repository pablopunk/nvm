# Review a user-facing change

Apply the relevant questions to the proposed design and diff. Follow repository verification rules. For Nevermind, leave runtime checks to CI and use permitted rig or CI artifacts for visual evidence. Identify any unobserved behavior explicitly.

- **Visual change.** With identical copy and data, what changed in the shapes, alignment, hierarchy or materials? Does it improve the whole window in both themes?
- **Depth.** Can you tell what sits above the pane and what is recessed? Check the highlight direction, contact shadows, boxed symbols and continuity below the query in both themes.
- **First glance.** What will the user notice, and what will they do next? Does the new surface match its closest shipped sibling in type, spacing, alignment, corners and contrast? Can a redundant element disappear?
- **Real content.** Try a long label, a large value, missing metadata and a constrained window in the design. Can you still distinguish the primary value, secondary detail and action in both themes? Aim for AA contrast, with a cue beyond color.
- **First action.** Where does typing go? What is initially selected? Do arrow keys follow the layout? Can a keyboard user reach every pointer action and see focus? Are shortcuts accurate and accessible names meaningful?
- **Transitions.** Consider first load, cached refresh, empty search, error, retry and reduced motion. What moves when data arrives? Does any passive update steal focus, reset navigation, blank content or announce routine work?
- **Return trip.** Trace open, edit, save, reopen, cancel and repeat. Does the value persist? Do focus, selection, scroll position and control sizes end up where expected? In the palette, include Command-K, its submenus, right-click and Escape.
- **Evidence.** Does the evidence show the actual change clearly? For motion inspect the transition itself. Distinguish a mockup, a static review and observed runtime behavior.
- **PR description.** Include side-by-side Before and After screenshots of every meaningful visual change. Match the fixture, theme, scale and viewport on the base and head. Refresh the pair after revisions. Upload to GitHub as attachments and embed them in the description. Keep screenshots out of Git and skip copy-only comparisons.
