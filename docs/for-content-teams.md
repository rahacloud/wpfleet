# wpfleet for content teams

This guide is for the people who write, edit and publish on the websites: editors, marketing teams and site owners. It explains, in plain words, what you can do on wpfleet's web page.

Your organization may show the page under its own name, logo and colors, so it may not say "wpfleet" at the top. The line at the bottom of every page, "Powered by wpfleet", tells you it is this tool.

## What wpfleet is for you

Your organization's WordPress websites run on servers that a platform team looks after. wpfleet is the tool they use to run all of them in the same way. Its web page gives you the everyday actions you need, without passwords to remember and without waiting for someone to do them for you.

Each website usually exists more than once. In this guide the copies are called by the names a page might show, for example:

- **Draft**, where new designs and plugins are tried first.
- **Preview**, a private copy where you check changes before anyone else sees them.
- **Live site**, the website your visitors see. The page marks it **Live** when your platform team has told it which copy that is.

The names on your page come from how your platform team set up wpfleet, so yours may be different, and they may be fewer or more copies than three.

## Sign in

Open the address your platform team gives you, for example `https://wpfleet.example.com`, and press **Sign in with your company account**. Use the same account as for email and your other work tools. There is no separate wpfleet password, and you never need a WordPress password.

After you sign in, you see only the websites you work on. Your platform team decides who can see which website and do which actions, based on the team you belong to in the company account. A button you are not allowed to use is not shown at all. If you expect a website or a button and do not see it, press **Need help?** at the top of the page, or ask your platform team.

Your sign-in lasts a working day (8 hours by default). After that, sign in again. **Sign out** is at the top of the page, beside your name.

The page is in English and Persian. It follows your browser's language at first. To change it, press the other language's name at the top of the page; the page keeps your choice until you sign out. In Persian, dates are in the Solar Hijri calendar.

## Your sites

The first page, **Your sites**, has one card for each website. A card shows:

- the website's name, and **View site**, which opens the website in a new tab;
- one line for each copy you may see (the live site first, then the copies that lead to it, for example Live site, then Preview, then Draft), with its status in words: **Online**, **Starting** (it is coming up, for example after a publish), **Down**, or **Status unknown** (the page could not check);
- **Open admin** on each line where you may sign in to the dashboard;
- when the last backup was made, for example "Backed up 3 hours ago", or "Could not check the backups right now" when the page could not check;
- **Backups and more**, which opens the website's own page, where you back up and restore;
- **Publish Preview to Live site**, when the preview copy has a newer version than the live site and you are allowed to publish it.

When you work on more than six websites, a search box at the top finds a website by part of its name or address as you type.

Press **Backups and more**, the website's name, or the name of one of its copies, to open its own page.

## A website's page

A website's page starts with its status, its address and its last backup. Below them are the actions you may use, each with one line that says what it does:

- **Open admin** and **View site**;
- **Publish**, when the copy it publishes from has a newer version;
- **Back up now** and **Restore a backup**.

Then comes the list of backups, in words, for example "Yesterday at 03:12 UTC", with the size of each and until when it is kept. Times on the page are in UTC.

People in the platform team also see **Technical details**, a closed section with the version numbers, the release history, what a deploy would change and the earlier versions of the website's settings, each with **Roll back to this version**. You do not need it.

## Open a website's admin without a password

Press **Open admin**. A new tab opens the website's WordPress dashboard, already signed in. You do not need, and never see, a WordPress password.

If the website has a WordPress administrator account with your work email address, you are signed in as that account, so the website's own records show your name on what you change. If it does not, you are signed in as the website's main administrator; ask your platform team to add an account for you if you want your own name on your changes.

Each **Open admin** works once, for a minute. If you need to go in again later, press the button again.

While a backup is being restored on a website, **Open admin** is greyed out for that website, and a line under it says why. It works again when the restore has finished. A publish or a backup does not stop it.

## Publish

When a change is ready on the preview copy, for example a new theme version or an updated plugin, **Publish Preview to Live site** puts the same version on the live website. It first opens a page that says which version goes where and, for the live website, that visitors see it as soon as it is done; nothing changes until you press **Publish now** there. Only people whose team is allowed to publish see this button.

Every publication is recorded with your name, so your team can always see who published what and when.

This publishes the website's design and plugins, not its posts and pages. Posts, pages and media you add in the WordPress dashboard are saved on that website straight away, and this button does not move them.

## Back up and restore

Every website is backed up automatically every night: its posts, pages, settings and uploaded media. Backups are kept for two weeks by default.

- **Back up now** makes an extra backup at once, for example before a big change.
- **Restore a backup** opens a page that says what a restore does. Choose a backup from the list, decide whether to restore the uploaded files too, and type the website's name to confirm. The name is there so that nobody restores the wrong website by mistake; capital letters and spaces around it do not matter. If it does not match, nothing is restored, and the same page comes back with your choices kept and a line under the name that says what to fix.

A restore replaces the website's posts, pages, users and plugin settings with the copy in the backup. Everything changed since that backup is lost, and a restore cannot be undone. If you may want today's content back, press **Back up now** first.

When you restore the uploaded files too, images and documents changed or deleted since the backup are put back as they were; files uploaded after the backup stay.

## Health

Every website's page has a **Health** section that refreshes itself every few seconds. It says whether the website is running normally, partly running or down, and for each running copy of it, in plain words, what it is doing: answering, starting, crashing, waiting for room on a server, or unable to download its image. It also shows how much processor time and memory each copy uses beside what it asked for, when one last ran out of memory, and the cluster's recent warnings. When you ask the platform team for help, the words in that section tell them where to look.

If your team may maintain the website, **Restart the site** starts its copies again and waits until they answer. It helps when the website hangs or ran out of memory. Visitors may get an error for a short while.

## Visitors and scheduled tasks

Every website's page has a **Visitors and scheduled tasks** section. It says:

- whether **maintenance mode** is on. While it is on, every visitor sees WordPress's "Briefly unavailable for scheduled maintenance" page instead of the website. WordPress turns it off by itself after 10 minutes.
- whether the website is **hidden from search engines**. A copy that is not the live website is usually hidden, so that it never shows up beside the live website in search results. The page warns you when the live website is hidden.
- the **scheduled tasks**, such as publishing a post you scheduled for later. WordPress runs them when someone visits the website, so on a quiet copy they can fall behind; a task more than a quarter of an hour late is marked **Overdue**.

If your team may maintain the website, the section also has **Turn on maintenance mode** (or **Turn off**), **Hide from search engines** (or **Show to search engines**), and **Run due tasks now**, which runs every task whose time has come, as a visit would.

## Maintenance

If your team may maintain a website, its page has a **Maintenance** section, and the line of each copy on **Your sites** shows **Database update needed** when WordPress needs to bring the database up to date after a new version of the website. That line can be a few minutes behind; the website's page always shows the current state.

- **Update database** does that update. **Back up the site first** is ticked, so a copy of the content is saved before the update; if that backup fails, the database is not touched. The box shows only when the website has backups. When the database is already up to date, the button changes nothing and saves no copy.
- **Clear cache and refresh permalinks** helps when pages show old content or links lead to "not found".
- **Plugins** lists the plugins installed on the website, each with **Turn on** or **Turn off**. Plugins marked **Always on** are part of the website and cannot be turned off here. Installing, updating or removing a plugin is not possible here: it reaches the website with a new version, as the platform team publishes it.

## Add or remove a website

Some people may also add a website to a copy that visitors do not see, or remove one from it; most editors do not see these buttons. **Add a site to …** on the home page asks for the website's name (small letters, digits and hyphens; it cannot be changed later), its addresses if it has its own, and the image tag if the platform team gave you one. The name has at most 29 characters, and the addresses must not be ones another website already uses. The new website starts empty, with its own database, and WordPress asks for its title and first administrator when you open it. If a website of the same name was removed from that copy before, it comes back instead, with its old database and uploaded files. **Remove this site** on a website's page takes it offline in that copy and deletes its settings, after you type its name. Its uploaded files, its database and its backups are kept until the platform team deletes them, so ask them if you removed the wrong one. The live website is never added or removed here.

## While an action runs

After you press **Publish now**, **Back up now**, **Restore the site** or a maintenance button (including the ones under **Visitors and scheduled tasks**), a page shows the steps in plain words as they happen. This can take a few minutes. You may leave the page; the work goes on.

When it ends, the page says what happened and what to do next: check the website, or try again and whom to ask. If it failed, it says what failed, for example "The backup failed."

## Who did what

**Activity** in the header shows who did what on the websites you can see. The first list is the actions on the server: who started each one, what it was, on which website and copy, when it started, how long it took and how it ended, with **Details** to its steps. The list keeps itself up to date while the page is open. The server keeps it in its memory only, for an hour after each action ends and for the last 100 of them, so it is empty again after the server restarts. The second list is the changes saved in Git, newest first: when, who, which websites each one changed, and what it was. When a change also touched websites you cannot see, the list says so instead of showing what it was. A change to the settings every website of a copy shares shows as "Every site in …". You can show one copy, one website, or both.

## Things to know

- **Plugin and theme updates do not happen in the dashboard.** The dashboard says that updates are turned off, and that is on purpose. The platform team tests each update on the copies before the live site first (Draft and Preview, in this guide's names), and it reaches the live website with **Publish**. This keeps the live website from breaking because of an untested update.
- **Everything is recorded.** Every action, including the ones that are refused, and every sign-in and sign-out, is written to a log with your name and the time. This protects you as much as the website.
- **One change at a time.** While a website is being published, backed up, restored or maintained, wpfleet does not start a second publish, backup, restore or maintenance action on the same website. The page tells you what is running; try again when it is done.

## Getting help

Press **Need help?** at the top of any page, or **Contact support** where a page offers it. Your organization chooses where these lead. If neither is there, contact your platform team. Tell them the website, which copy it was (by the name the page shows, for example Preview or Live site), and what you pressed.
