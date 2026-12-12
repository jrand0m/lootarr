# Calendar feed

lootarr publishes its calendar as an iCalendar feed, so the episodes airing and the movie release
dates you monitor show up in the calendar app on your phone or desktop next to everything else.

## Subscribing

1. Open **Wanted › Calendar** and choose **Subscribe**.
2. Copy the calendar address.
3. Add it to your calendar app as a subscription (often called "Add calendar from URL",
   "Subscribe to calendar" or "From the internet").

The address looks like this:

```text
https://lootarr.example.com/feed/calendar.ics?apikey=<read-only key>
```

When lootarr runs under a base path, the address includes it. Calendar apps refresh subscriptions
on their own schedule, usually every few hours; lootarr lets them cache an answer for five minutes.

## What the address grants

The address carries the **read-only assistant key**. Whoever holds it can read the calendar and
use the read-only assistant endpoint (`/mcp`), which looks things up and never changes anything.
The feed also accepts the full API key, from the address, an `X-Api-Key` header or an
`Authorization: Bearer` header, for tools that prefer a header.

The feed answers the key alone: it works the same from any network and with any login setup, which
is what calendar apps need.

## Ending a subscription

Rotate or revoke the read-only key in **Settings › General** (Assistants). Every address made with
the old key stops working at once; subscribe again with the new address where you still want the
calendar.

## What the feed contains

- **Window**: from seven days ago to 28 days ahead, moving with the current time.
- **Episodes** of monitored episodes in monitored series, at their air time in UTC (calendar apps
  show it in your own time zone), lasting the episode's runtime (30 minutes when unknown).
- **Movie releases** of monitored movies, as all-day events on their date: in cinemas, digital
  release and physical release each appear on their own day.
- **Status** in each event's description: Wanted, Queued, On disk or Not available yet.
- Kinds that are switched off are left out; kinds in shadow mode are included.

Each event keeps the same identifier between refreshes, so calendar apps update an event in place
when its date or status changes.
