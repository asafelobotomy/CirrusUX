# Error codes of Git hosting

When something goes wrong with [Git hosting](GIT.md), the message ends with
a code, such as `(CG-301)`. The words may change from one release to the
next; the code and its meaning don't. Quote it when you ask for help or
report a problem.

## Where you see them

- **In your terminal**, from `git clone`, `fetch` and `push`:

  ```
  remote: CirrusUX CG-201: The push would rewrite a protected branch.
  remote: Pull the branch, combine it with your work and push without --force. ...
  remote: More: https://homeserver.example.ts.net/#/git/-/errors/CG-201
  ```

- **In the panel**, in messages on the Git page. The code is a link to what
  it means. **Error codes** at the foot of the Git page lists them all.
- **In Activity**, for a push that was refused in part or whole:
  `Pushed to notes: main (refused, CG-201)`.
- **In the gateway's log**, each time a code is given out, with git's own
  words where there are any:

  ```sh
  journalctl -u cirrusux-gateway | grep CG-201
  ```

  Only `CG-101` isn't there: git gets it on the first request of every
  clone and push that signs in with a token.

A message without a code comes from the git on your own computer, which
stops some pushes before they reach the server (`rejected ... fetch first`,
for example), or from Builds, which has no codes yet.

The first digit says where it went wrong: 1 signing in, 2 pushes, 3
repositories, 4 importing, 5 GitHub, 9 the server. A code is never used
again for something else.

## Reporting a problem

Open the code's page in the panel and press **Copy for a report**: it
copies the code, what it means and the version of CirrusUX, and nothing
about your repositories. Add what you did, and the lines from the log if you
can. Look through them first: they can name your repositories and branches.

<!-- The rest is written from internal/githost/codes.json. -->

## Signing in and tokens

### CG-101: Git has to sign in

The request came without a sign-in the gateway accepts: no access token, and no Tailscale identity of someone who may use the panel.

**What to do:** Make an access token on the Git page and give it as the password when git asks. Over Tailscale, check that your login is in CIRRUS_ALLOWED_USERS.

### CG-102: The access token isn't accepted

The password git sent isn't an access token this server knows. It was mistyped, revoked, or saved from another server.

**What to do:** Remove the saved password from git's credential helper, make a new token on the Git page and use that.

### CG-103: The token's owner may no longer sign in

The token is real, but the person who made it is no longer in CIRRUS_ALLOWED_USERS.

**What to do:** Add the person back to CIRRUS_ALLOWED_USERS, or use a token made by someone who is on it.

### CG-104: This token can only read

A push was tried with a token that was made for reading.

**What to do:** Make a token that can read and write on the Git page and push with that.

### CG-105: The token can't be made as asked

Its name is empty, longer than 60 characters or more than one line, or it asks for something other than reading, or reading and writing.

**What to do:** Give it a short name on one line, and choose what it may do.

### CG-106: There's no such token

The token was already revoked, or belongs to someone else.

**What to do:** Reload the Git page to see the tokens you have.

### CG-107: Your account can only read this repository

What your account may do in Code lets you read repositories, and change only the ones you made, or none.

**What to do:** Push to a repository of your own, or ask an owner to change it on the People page.

## Pushes

### CG-201: The push would rewrite a protected branch

A forced push would replace the history of a branch that is protected. One push that rewrites a protected branch along with others is refused for all of them.

**What to do:** Pull the branch, combine it with your work and push without --force. To rewrite it on purpose, change Protected branches on the repository's Settings tab.

### CG-202: The default branch can't be deleted

The push, or the change in the panel, would delete the branch that new clones check out.

**What to do:** Make another branch the default on the repository's Settings tab, then delete this one.

### CG-203: The push is too large

The push is larger than CIRRUS_GIT_MAX_PUSH_MB allows (1024 MB unless it was changed).

**What to do:** Push in smaller parts, an older commit first, or raise CIRRUS_GIT_MAX_PUSH_MB in gateway.env and restart the gateway.

### CG-204: The push brings damaged or unsafe files

git checked what was sent and found a damaged or missing object, or a file name or .gitmodules entry that could attack whoever clones it. git's lines in your terminal say which.

**What to do:** Run git fsck in your clone and repair or remove the object it names, then push again.

### CG-205: The repository is being changed

Someone is renaming or deleting the repository, or changing its default branch, and a push can't run at the same time.

**What to do:** Push again in a moment. If the repository was renamed, use its new address.

### CG-206: The branch or tag couldn't be updated

Another push changed it at the same moment, or its name clashes with one that exists: feature and feature/x can't both be branches.

**What to do:** Fetch, then push again. If the names clash, rename or delete one of the two.

### CG-207: The push uses a name git doesn't allow

The branch, tag or other ref has a name the server's git refuses to make.

**What to do:** Rename the branch or tag in your clone, then push it.

### CG-208: git refused the push

The server's git refused the push for a reason that has no code of its own. Its own words are in your terminal.

**What to do:** Read git's words. If they don't help, look in the gateway's log at the time of the push.

### CG-210: The tag is protected

A push tried to move or delete a tag the repository protects. Version tags such as v1.2 are protected unless that was changed. Nothing else in the same push was kept.

**What to do:** Push a new tag instead. To move this one on purpose, change Protected branches and tags on the repository's Settings tab, or delete the tag in the panel first.

### CG-211: The push couldn't be checked against protected tags

The repository protects tags, and the list of what the push changes was compressed, damaged or longer than the gateway reads.

**What to do:** Push fewer branches and tags at once.

### CG-220: The commit hasn't passed its builds

The repository's default branch only takes commits whose builds passed. This one was never built, is still building, or failed. Nothing else in the same push was kept.

**What to do:** Push the commit to another branch, let it build there, and push it to the default branch once it has passed. To push without that, change Tests before the default branch on the repository's Settings tab.

### CG-221: The push couldn't be checked for passed builds

The repository's default branch only takes commits whose builds passed, and what the push changes, or which branch is the default, couldn't be read.

**What to do:** Push fewer branches and tags at once.

## Repositories and what is in them

### CG-301: There's no such repository

The repository was renamed or deleted, or its name is mistyped.

**What to do:** Compare the address with the one on the repository's page. A deleted repository can be restored from Deleted repositories.

### CG-302: The repository name can't be used

A name uses lower-case letters, digits, dots, dashes and underscores, starts with a letter or digit, is up to 64 characters and doesn't end in .git.

**What to do:** Choose a name that fits.

### CG-303: The repository name is taken

Another repository has that name, or it is the name this one has now.

**What to do:** Choose another name, or rename or delete the other repository first.

### CG-304: Another change is still running

A push or another change to the same repository hasn't finished.

**What to do:** Wait a moment and try again.

### CG-305: The setting isn't valid

A description, a protection choice, a page number or a download type isn't one the gateway takes.

**What to do:** Reload the page and choose again. A description is one line of up to 200 characters.

### CG-306: There's no such branch, tag or commit

It was deleted or never pushed, or its name is mistyped.

**What to do:** Look at the repository's Branches and Tags tabs. A branch or tag deleted in the panel can be put back from Activity for 30 days.

### CG-307: The branch, tag or commit name can't be used

git doesn't allow the name, or no name was given.

**What to do:** Use a name without spaces, two dots in a row or any of ~ ^ : ? * [ \, and don't start it with a dash.

### CG-308: The branch or tag already exists

There is one with that name in the repository, and it isn't overwritten.

**What to do:** Delete or rename the one that is there first.

### CG-309: The deleted commits are gone

The commits of a deleted branch or tag are kept for 30 days, and that has passed.

**What to do:** Push the branch or tag again from a clone that still has it, or restore the repository from a backup.

### CG-310: There's no such file or folder

It isn't in the repository at this branch, tag or commit.

**What to do:** Choose another branch, or look in the Commits tab for when it was removed or renamed.

### CG-311: The path can't be used

The path is empty, leads out of the repository, or names a folder where a file is needed or the other way round.

**What to do:** Go back to the Files tab and open it from there.

### CG-312: The repository is empty

Nothing has been pushed to it yet.

**What to do:** Push a branch first. The repository's page shows the commands.

### CG-313: There's no such deleted repository

It was already restored or deleted for good.

**What to do:** Reload the Git page to see what is in Deleted repositories.

### CG-314: The typed name doesn't match

Deleting for good asks for the repository's name, and something else was typed.

**What to do:** Type the name exactly as it is shown.

### CG-315: The health check found damage

git read every object of the repository and found one missing or damaged, usually after a disk fault or a restore that left files out. The repository's Settings tab lists what git said.

**What to do:** Don't delete your clones. If a clone on your computer is complete, make a new repository here and push everything to it (git push --mirror). Otherwise restore the repository's folder from a backup, then check the disk.

### CG-321: There's no such release

The tag has no release here, or the release was deleted.

**What to do:** Look at the repository's Releases tab. A deleted release can be put back from Activity for 30 days.

### CG-322: The tag already has a release

A tag has one release at most.

**What to do:** Change the release that is there, or delete it first.

### CG-323: The title or notes can't be used

A title is one line of up to 200 characters, and notes are text of up to 100 KB.

**What to do:** Shorten it. Longer notes can go in a file of the release.

### CG-324: The file's name can't be used

A release's file has a plain name of up to 200 characters, with no slashes, that doesn't start with a dot.

**What to do:** Rename the file and add it again.

### CG-325: The release already has a file of that name

A file that people may have downloaded isn't replaced in place.

**What to do:** Delete the old file from the release first, or give the new one another name.

### CG-326: The release has no such file

No file of that name is in the release, or it was deleted.

**What to do:** Look at the release's list of files. A deleted file can be put back from Activity for 30 days.

### CG-327: The release can't take the file

A release holds up to 200 files, of up to 2 GB each.

**What to do:** Pack several files into one, or split a large one.

### CG-328: The file didn't arrive whole

The connection ended before all of the file was sent. Nothing of it was kept.

**What to do:** Send it again.

### CG-329: The tag is on another commit

The release was asked for at one commit, and its tag is already there at another.

**What to do:** Leave the commit out to release the tag as it is, or pick another tag.

## Importing and bringing in from GitHub

### CG-411: GitHub refused the token when bringing changes in

The token has expired, was revoked, or may not read this repository.

**What to do:** Make a fine-grained token with read access to the repository's Contents, and set it on the Settings tab.

### CG-412: GitHub has no such repository to bring in from

The repository doesn't exist on GitHub, or the token can't see it (GitHub answers the same for both).

**What to do:** Check the address on the Settings tab, and that the token covers this repository.

### CG-413: GitHub couldn't be reached to bring changes in

The gateway's machine has no way to github.com right now, or GitHub is down.

**What to do:** Check the machine's internet connection and try again.

### CG-414: What GitHub sent didn't pass git's checks

git found a damaged or unsafe object in what came from GitHub, so nothing was brought in.

**What to do:** Run git fsck in a clone from GitHub to find the object, and repair it there.

### CG-415: Bringing in from GitHub failed

git couldn't fetch from GitHub, for a reason that has no code of its own.

**What to do:** Look in the gateway's log for git's own words, and try again.

### CG-421: The address can't be imported

Only https:// addresses of a repository can be imported.

**What to do:** Use the address the site offers for cloning over HTTPS, such as https://github.com/owner/project.git.

### CG-422: The address is inside your own network

The address, or one it redirects to, is this machine or another one on your network, which imports don't reach unless you allow it.

**What to do:** To import from a server of your own, set CIRRUS_GIT_IMPORT_PRIVATE=1 in gateway.env and restart the gateway.

### CG-423: The address redirects somewhere unusable

It redirects off https://, more than five times, or to a page that isn't a Git repository.

**What to do:** Open the address in a browser and import the one you end up at.

### CG-424: The other site wants a sign-in

The repository is private or doesn't exist (many sites answer the same for both), or the token in the address was refused.

**What to do:** Check the address. For a private repository, put a token that can read it in the address: https://user:token@github.com/owner/project.git.

### CG-425: There's no repository at that address

The other site answered, but has no Git repository there.

**What to do:** Check the address for typing mistakes.

### CG-426: The other site couldn't be reached

Its name wasn't found, or it didn't answer.

**What to do:** Check the address, and that the gateway's machine can reach the internet.

### CG-427: The other site's certificate isn't trusted

Its certificate has expired, is for another name, or was signed by an authority this machine doesn't know.

**What to do:** For a server of your own, add its authority to the gateway machine's trusted certificates. Otherwise tell the site's owner.

### CG-428: The import failed

git couldn't copy the repository, for a reason that has no code of its own. The message ends with git's own words.

**What to do:** Try again. If it keeps failing, clone it on your computer and push it to a new, empty repository here.

### CG-429: What the address sent didn't pass git's checks

git found a damaged or unsafe object in the repository being imported, so nothing was kept.

**What to do:** Run git fsck in a clone from that address to find the object. If the repository is yours, repair it there and import again.

## Copies and releases on GitHub

### CG-521: The GitHub address isn't set or can't be used

Copying needs the repository's address on GitHub, written as https://github.com/owner/repository.

**What to do:** Set it under Copy to GitHub on the repository's Settings tab.

### CG-522: No GitHub token is set

The gateway needs a token to sign in to GitHub, and none has been given.

**What to do:** Set one on any repository's Settings tab, under Copies to GitHub, for every repository.

### CG-523: GitHub has commits this server doesn't

A branch or tag on GitHub has moved on by itself, for example through a pull request merged there. Nothing on GitHub is overwritten, so the copy stopped.

**What to do:** Pull the branch from GitHub into your clone, push it here, and the next copy goes through.

### CG-524: GitHub refused the token

The token has expired, was revoked, or may not write to this repository.

**What to do:** Make a fine-grained token with read and write access to the repository's Contents, and set it on the Settings tab. Pushing workflow files needs access to Workflows too.

### CG-525: GitHub has no such repository

The repository doesn't exist on GitHub, or the token can't see it (GitHub answers the same for both).

**What to do:** Make the repository on GitHub first, check the address, and check that the token covers it.

### CG-526: GitHub couldn't be reached

The gateway's machine has no way to github.com right now, or GitHub is down.

**What to do:** Check the machine's internet connection and www.githubstatus.com. Copies that run by themselves are tried again.

### CG-527: The copy to GitHub failed

GitHub or git refused it for a reason that has no code of its own, such as a branch rule on GitHub or a file over 100 MB.

**What to do:** Look in the gateway's log for git's words at that time.

### CG-528: That doesn't look like a GitHub token

A token is 20 to 512 characters without spaces.

**What to do:** Copy the whole token from GitHub and paste it again.

### CG-529: The rule for copying isn't valid

The way of copying isn't one of those offered, or the hours aren't a whole number from 1 to 720.

**What to do:** Choose the rule again on the Settings tab.

### CG-530: Copies to GitHub are off for this repository

A release is published with the settings of Copy to GitHub, and this repository's are off.

**What to do:** Set its GitHub address and when to copy on its Settings tab, then run the tag's build again.

## The server

### CG-901: Git hosting is off

CIRRUS_GIT isn't 1 on the gateway, or git there is missing or too old, which the gateway's log says when it starts (CG-907).

**What to do:** Turn it on as docs/GIT.md describes, and restart the gateway.

### CG-902: The server is busy with other git requests

16 clones, fetches and pushes are running, and none ended within 10 seconds.

**What to do:** Try again in a moment.

### CG-903: git took too long and was stopped

Browsing stops after 30 seconds, a download after 10 minutes, and a clone, push or import after 30 minutes.

**What to do:** Try again when the server is less busy. A very large history can be cloned in parts: git clone --filter=blob:none.

### CG-904: git failed on the server

The server's git stopped with an error that isn't expected in normal use, such as a damaged repository or a full disk.

**What to do:** Look in the gateway's log at that time, and check the free space where the repositories are.

### CG-905: The gateway couldn't save the change

Writing to the gateway's data folder failed: the disk is full, or the folder isn't writable.

**What to do:** Check the free space and the owner of the gateway's data folder, then try again.

### CG-906: The answer is too large to show

The folder, history or list of branches is larger than the panel reads.

**What to do:** Look at it in a clone instead.

### CG-907: git is missing or too old on the server

Git hosting needs git 2.30 or newer, and the gateway didn't find it when it started.

**What to do:** Install or upgrade git on the gateway's machine (apt install git on Debian), then restart the gateway.

### CG-908: The gateway couldn't read the request

What was sent isn't what the gateway expects, usually because the page is from an older version.

**What to do:** Reload the page and try again.

### CG-909: The address isn't one git can use

Only clone, fetch and push are served here, at addresses that end in .git. Git LFS isn't supported.

**What to do:** Copy the clone address from the repository's page. If the repository uses Git LFS, turn it off for this remote.
