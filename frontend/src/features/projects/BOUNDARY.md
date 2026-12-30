# Projects feature boundary

Owns the thin project rail (FH-150, FH-230): All projects and a mark for
each project changed in the last 30 days, in the API's order, with its
Needs you count, repair mark and accessible name; full names, in the
rail slid out as a filtered list (`useSlideOut`) or in a wave (`NameWave`,
its shape in `wave.ts`); the pop-outs of older projects and of those that do
not fit; and choosing the scope (PRJ-6). A project's image covers its mark
(FH-151).

Owns the page header's project badge as a control, `ProjectImageMenu`:
choose, replace or remove the project's image, with the server's refusal
shown in the menu. The shell gives it the API calls and the toast.

Does not own the 30-day split, how many fit, matching or colours
(`model/projectRail`), loading the project list, the image endpoints
(`api/files`), routing (`app/`) or the card and board views.
