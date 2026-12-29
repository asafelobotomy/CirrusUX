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

  That is a push the server refused. When git can't sign in, or asks for
  something that isn't there, the answer is one line with the code at its
  end and no link:

  ```
  remote: This access token isn't accepted (CG-102)
  fatal: Authentication failed for 'https://homeserver.example.ts.net/git/notes.git/'
  ```

  A protected tag (`CG-210`) is refused inside git's own line for it:
  `! [remote rejected] v1.0 -> v1.0 (… (CG-210))`.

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
for example), or from a build: why a build or a step failed is in the
build's own words and log, and only a build that isn't there has a code.

The first digit says where it went wrong: 1 signing in, 2 pushes, 3
repositories, 4 importing, 5 GitHub, 6 builds, 7 pull requests, 9 the
server. A code is never used
again for something else.

## Reporting a problem

Open the code's page in the panel and press **Copy details**: it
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

The token is real, but the person who made it is not the panel's owner any more. A token made while signed in with the home network password stops working when that password is switched off.

**What to do:** Sign in to the panel as its owner and make a new token on the Git page.

### CG-104: This token can only read

A push was tried with a token that was made for reading.

**What to do:** Make a token that can read and write on the Git page and push with that.

### CG-105: The token can't be made as asked

Its name is empty, longer than 60 characters or more than one line, you have a token with that name already, or it asks for something other than reading, or reading and writing.

**What to do:** Give it a short name of its own on one line, and choose what it may do.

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

The branch, tag or other ref has a name the server's git refuses to make, or is a branch or tag called HEAD, which git keeps for itself.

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

### CG-212: The push has a secret in it

A file the push adds holds something shaped like a private key or an access token. Nothing was kept. The check looks at new files up to 1 MiB and names the file and line, never the secret.

**What to do:** Take the secret out of the commits (git commit --amend or git rebase) and push again, and replace the secret if it ever left your computer. If it isn't a secret, push with git push -o allow-secrets, or turn the check off under Push rules in the repository's Settings.

### CG-213: The push has a file that is too large

The repository's push rules set a largest file size, and a file the push adds is over it. Nothing was kept.

**What to do:** Take the file out of the commits and push again, or raise the limit under Push rules in the repository's Settings.

### CG-214: The push has a file whose name is blocked

The repository's push rules list file names that aren't taken, such as .env, and the push adds one. Nothing was kept.

**What to do:** Take the file out of the commits and push again, or change the list under Push rules in the repository's Settings.

### CG-220: The commit hasn't passed its builds

The repository's default branch only takes commits whose builds passed. This one was never built, is still building, or failed. Nothing else in the same push was kept.

**What to do:** Push the commit to another branch, let it build there, and push it to the default branch once it has passed. To push without that, change Require passing builds on the repository's Settings tab.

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

**What to do:** Use a name without spaces, two dots in a row or any of ~ ^ : ? * [ \, and don't start it with a dash, nor it or a part after a slash with a dot. HEAD is git's own name.

### CG-308: The branch or tag already exists

There is one with that name in the repository, and it isn't overwritten. Or the name is a folder of one that is there: feature can't be made beside feature/one, nor the other way round.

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

**What to do:** Set one on any repository's Settings tab, under Copies to GitHub.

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

### CG-531: The address for notices isn't one that can be used

Notices are posted to an http or https address with a host, such as an ntfy topic. The one given has something else in it, a name and password, or no host. Or a test was asked for before any address was set.

**What to do:** Write it as https://ntfy.sh/your-topic, or the address of your own server, and choose how it takes them: ntfy or JSON.

### CG-532: A notice couldn't be posted

The gateway posted a notice to the address set for them, and it couldn't be reached or didn't answer with success. The notice is still in the panel.

**What to do:** Check the address and that the gateway can reach it, then press Send a test on the Repositories page.

### CG-541: That address can't take webhooks

A webhook goes to an http or https address with a host, without a name or password in it, and a repository can have up to five.

**What to do:** Write it as https://host/path. A key belongs in the Secret field, which signs each message.

### CG-542: The webhook wasn't taken

The address couldn't be reached from the gateway's machine, didn't answer within 10 seconds, or answered with something other than success. One that was slow to answer may have got the message all the same. Redirects aren't followed.

**What to do:** Check the address and that the gateway's machine can reach it, then press Send a test.

### CG-551: No list of dependencies to check

The dependency check reads go.mod, package-lock.json, requirements.txt and Cargo.lock at the top of the default branch, and the repository has none of them, or they are larger than 16 MiB.

**What to do:** Commit a lock file at the top of the repository. Files in folders further down aren't read.

### CG-552: The dependency check couldn't ask

The gateway's machine couldn't reach api.osv.dev within 30 seconds, or its answer wasn't what was expected. Nothing was saved, and the last result stands.

**What to do:** Check that the gateway's machine can reach the internet, then try again.

### CG-561: The release has no such AUR package

The release was made without that package: aur: in the pipeline names the folders to keep, and a build only adds them to the release it makes. Or its files were damaged since.

**What to do:** Open the repository's Releases tab and pick a package listed under the release. To add one, name its folder under aur: in the pipeline and release a new version.

### CG-562: The folder isn't an AUR package

Each folder under aur: is named after its package and holds a PKGBUILD and a .SRCINFO, with no folders inside, up to 100 files, and no file over 256 KB.

**What to do:** Look at what the build's step put in the folder. makepkg --printsrcinfo > .SRCINFO makes the second file.

### CG-563: The package isn't ready to submit

The check found a problem: the version isn't the release's or isn't newer than the AUR's, a checksum is missing or wrong, a file it names isn't there, or the release is a draft or a pre-release.

**What to do:** Open the package on the Releases tab, which lists each problem. Put it right in the repository and release again.

### CG-564: This server has no key for the AUR

Packages are submitted with an SSH key this server makes for itself, and it has none yet.

**What to do:** On the Repositories page, press Create key under AUR key, and add the line it shows to your account on aur.archlinux.org.

### CG-565: The AUR couldn't be reached

The AUR was down or in maintenance, the gateway's machine couldn't reach aur.archlinux.org on ports 443 and 22, or OpenSSH isn't installed there. Nothing was submitted.

**What to do:** Try again later: the package stays ready on the release. If it keeps failing, check that the gateway's machine can reach port 22 outside, and that ssh is installed.

### CG-566: The AUR's host key is another one

The server that answered for aur.archlinux.org showed another key than the one built into CirrusUX. Something may be in between, or the AUR changed its key. Nothing was sent.

**What to do:** Look for news of a changed key on archlinux.org. If there is some, update CirrusUX. If there is none, don't submit from this network.

### CG-567: The AUR didn't let this server in

The server's key isn't on an AUR account, or it is, but that account doesn't maintain the package.

**What to do:** Copy the key from AUR key on the Repositories page to SSH Public Key under My Account on aur.archlinux.org. If it's there, check who maintains the package.

### CG-568: The package changed on the AUR meanwhile

The AUR has a commit that wasn't there when you compared, by you from elsewhere or by a co-maintainer. Nothing was overwritten.

**What to do:** Open the package again, look at the new comparison, and submit it if it is still right.

### CG-569: The AUR refused the package

The AUR checks each commit it is sent and turned this one down, or git failed on the way. The message has the AUR's own words where it gave any.

**What to do:** Do what the AUR's message says, and release again if files have to change. Without one, look in the gateway's log at that time.

## Builds

### CG-601: There's no such build

A repository keeps its 30 newest builds, so an older one was cleared away. Or the build's repository was deleted.

**What to do:** Open the repository's Builds tab for the builds it has. A deleted repository's builds come back when it is restored.

## Pull requests

### CG-701: There's no pull request with that number

The repository has no pull request with the number asked for. Numbers start at 1 in each repository and are never used twice.

**What to do:** Open the repository's Pull requests tab and pick it from the list.

### CG-702: A pull request needs two different branches

The branch to bring and the branch to go into are the same one.

**What to do:** Pick the branch with your work as the first, and the branch it should go into, usually the default branch, as the second.

### CG-703: A branch of the pull request isn't there

The branch to bring, or the branch to go into, doesn't exist in the repository. It was mistyped, never pushed, or deleted since.

**What to do:** Push the branch, or restore it from Activity if it was deleted in the last 30 days, and try again.

### CG-704: There is nothing to merge

The branch has no commits that the branch it would go into lacks: it was merged already, or nothing was pushed to it yet.

**What to do:** Push your commits to the branch first. If it was merged already, there is nothing left to do.

### CG-705: These two branches already have an open pull request

An open pull request already brings this branch into that one. A second would show the same changes.

**What to do:** Use the one that is open: the message gives its number. Close it first if you want to start again.

### CG-706: The title or description can't be used

The title is empty or longer than 200 characters, or the description is longer than 64 KB or isn't text.

**What to do:** Give a short title on one line, and keep long material in the repository rather than the description.

### CG-707: The pull request is no longer in that state

It was closed or merged already, or it is open, so what was asked doesn't apply: only an open one can be closed or pointed at another branch, and only a closed one reopened.

**What to do:** Reload the page to see its status. A merged pull request stays merged; open a new one for further work.

### CG-708: The pull requests couldn't be read or saved

The gateway couldn't read or write the records in the repository's cirrus-pulls folder: the disk is full, the folder's owner changed, or a record was damaged.

**What to do:** Look in the gateway's log for this code, which names the file and the reason. Free space or fix the owner of the repository's folder, and try again.

### CG-711: The two branches clash

Both branches changed the same lines, or one changed a file the other deleted, so git can't join them by itself. The two may also share no history at all.

**What to do:** Settle it on your computer: check out the pull request's branch, merge the branch it goes into, fix the files git names, commit and push. The pull request's page gives the commands. Then merge again.

### CG-712: The branch can't simply be moved forward

Moving forward only works while the target branch has no commits the pull request's branch lacks. It has some.

**What to do:** Merge with a merge commit or as one squashed commit instead, or rebase the branch onto the target on your computer and push it.

### CG-713: git on the gateway is too old to merge here

Merging without a working copy needs git 2.38 or newer on the machine the gateway runs on. With an older git only moving forward works.

**What to do:** Update git on the gateway machine and restart the gateway, or merge on your computer and push: the pull request is then marked merged by itself.

### CG-714: A branch moved while it was being merged

Someone pushed to one of the pull request's two branches between the check and the merge, or a push was still running.

**What to do:** Reload the pull request, look at what arrived, and merge again.

### CG-715: The merge has no name to be made in

A merge commit or a squashed commit needs an author. Your Git profile has no name or no e-mail address.

**What to do:** Open your Git profile from the Git page, give your name and at least one e-mail address, and merge again.

### CG-716: That isn't a way to merge

The request named a way of merging the server doesn't know. The ways are a merge commit, one squashed commit, and moving forward.

**What to do:** Pick one of the three on the pull request's page.

### CG-717: The merge can no longer be undone

Undoing puts the target branch back where it was, which is only safe while the merge is still its newest commit and hasn't been copied to GitHub. Something was pushed on top, the merge was copied, or the pull request wasn't merged from the panel.

**What to do:** Make a commit that reverts it instead: on your computer, git revert the merge and push.

### CG-718: The merge has to wait for builds

The repository's default branch only takes commits whose builds passed, and what this merge would put there hasn't been built, is still building, or failed.

**What to do:** Use Merge when builds pass on the pull request's page: the merged result is built first and lands by itself once it passes. To merge without that, change Require passing builds on the repository's Settings tab.

### CG-719: Nothing would build the merged result

Merge when builds pass builds what the merge would put on the branch, with the pipelines that build that branch. Builds are off on this server, or no pipeline in the branch builds the one it goes into, so there is nothing to wait for.

**What to do:** Merge straight away instead, or add a pipeline that builds that branch (docs/BUILDS.md).

### CG-720: No note with that number

The pull request has no note with that number. It may have been deleted already.

**What to do:** Reload the pull request's page.

### CG-731: That to-do can't be saved

A to-do is one line of up to 500 characters, and a repository's list holds up to 500 of them.

**What to do:** Shorten it, or delete the ones that are done.

### CG-732: No to-do with that number

The list has no to-do with that number. It may have been deleted already.

**What to do:** Reload the page.

### CG-733: The to-do list couldn't be read or saved

The file cirrus-todo.json in the repository's folder is damaged or can't be written: the disk is full, or the folder isn't the gateway's.

**What to do:** Check the free space and the owner of the repositories folder. The gateway's log names the file.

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
