---
title: Privacy Policy
updated: 2026-12-01
---

<div class="legal-callout">
<p><strong>%BRAND% is an unofficial WhatsApp client.</strong> It is not made, endorsed or supported by WhatsApp LLC or Meta Platforms, Inc. Messages you send through %BRAND% still travel through WhatsApp, which handles them under its own policies.</p>
<p>This document is published in English only. The console around it is translated; this text is not.</p>
</div>

This policy explains what %BRAND% stores, who can see it, how long we keep it, and how you take it out or delete it. It follows Indonesia's Personal Data Protection Law (Law No. 27 of 2022). "We" means the operator of %BRAND%, an individual working under the altalune.id name.

## 1. Who is responsible

There are two roles, and they depend on the data.

- **Your account data** (section 2, first list): we decide how it is used, so we are its controller.
- **Your messages, chats, contacts and media**: you, or your organization, decide whom to message and why, so you are the controller and we process that data for you. We use it only to run %BRAND% for you, to keep it secure, and as the law requires. You are responsible for having a lawful basis, and any consent the law requires, from the people you message. If one of them asks us about their data, we pass the request to you and help you answer it.

## 2. What we store

About you:

- your email address, display name, language, and the ID the Altalune identity service gives you;
- for an account that signs in with a password instead, a hash of that password, never the password itself;
- when you accepted these terms, when you last signed in, and whether your account is suspended;
- the organizations and projects you belong to, your role in each, and invites, which hold the invited email address and expire after 7 days;
- API key names, scopes and last-used times; we keep only a hash of each key, never the key itself;
- an activity log of changes in your organization: members added, joining and removed, invites sent and revoked, API keys created, widened and revoked, webhooks changed and the organization renamed. Each entry records who made the change, by email address, and the email address it concerns, such as the invited person's. Staff support visits are listed there too. A separate operator log records limit changes and account suspensions the same way.

For each WhatsApp number you link:

- its phone number, WhatsApp IDs, display name, device type and connection status;
- the encryption keys and session data WhatsApp needs to treat %BRAND% as a linked device. Anyone holding them could act as that linked device, so we keep them only in our database, behind its access controls.

From your chats, as your processor:

- message text, type, time, sender and delivery and read status, and the message as WhatsApp sent it;
- chat and group names, and the names, phone numbers and WhatsApp IDs of the people you talk to;
- information about media files (type, size, file name) and the keys to fetch them from WhatsApp. We do not keep copies of received media. A file you send is held only until it is sent or fails.

For webhooks:

- each webhook's address, description and chosen events; its signing secret is encrypted;
- a copy of each event waiting to be delivered, and a log of each delivery attempt with the receiver's response.

Technical data: request logs with the time, method, path, status, request ID and IP address. To stop abuse we count requests per IP address, API key, account and organization in memory for a short time; those counts are never written to our database.

We do not use analytics, advertising or tracking cookies.

## 3. Why we use it

- To run %BRAND% for you: sign you in, link numbers, send and receive messages, deliver webhooks. Basis: our contract with you, and, for chat data, your instructions as controller.
- To keep %BRAND% secure and stop abuse such as spam and break-ins. Basis: our legitimate interest and our legal duties.
- To email you about invites, a disconnected number, staff support visits, and changes to these documents or to fees. Basis: our contract with you.
- To follow the law and answer lawful requests. Basis: legal obligation.

We never sell your data, use it for advertising, or use it to train machine learning models.

## 4. Who sees it

- **WhatsApp (Meta)** receives every message you send through a linked number.
- **Your webhook addresses** receive the events you choose, including message text and sender details. You pick these addresses; we do not control what happens there.
- **AI agents and tools you connect** read and send messages with the access you grant them.
- **Our service providers**, only to run %BRAND%: Railway (servers and job queue), Neon (database), Resend (email) and the Altalune identity service (sign-in), together with the upstream identity provider you choose there, such as Google.
- **Our staff**, only as section 5 describes.
- **Authorities**, when the law requires it.

## 5. Staff access

Our staff run %BRAND% through an operator console. It shows organizations with their plan and how many members, projects and linked numbers they have, the names of each organization's projects, and accounts with their email address, name, sign-in times and suspension. It does not show messages, chats or contacts. Staff use it only to support you, to enforce our terms and limits, to investigate abuse or a security problem, or when the law requires it. Every limit change and suspension they make is recorded with who made it.

To answer a support request, staff can open a read-only support visit to your organization. Each visit needs a written reason, ends after 60 minutes unless renewed, is emailed to the organization's owners when it starts, and is listed in the organization's Activity page. During a visit staff see counts and settings only: message text, media, chat names, contact names and phone numbers stay hidden from them, and they cannot change anything.

## 6. How long we keep it

- **Messages:** each project sets its own retention, from 1 to 365 days, 30 days by default. A nightly job deletes older messages.
- **Chats and contacts:** until you delete the linked number or the project.
- **Linked-number keys and session data:** until you unlink or delete the number.
- **Webhook events and delivery logs:** 30 days after an event is delivered or finally fails. An event still waiting to be delivered stays until then.
- **Failed background jobs:** up to 30 days, for diagnosis.
- **Email content:** deleted once the email is sent or fails; the send record is removed after 30 days.
- **Activity logs:** kept while the organization exists, and at least 1 year. An entry stays after the account it names is deleted. Entries hold the email address of who made each change and of who was invited.
- **Your account and organizations:** while your account is active, and deleted on request (section 8).
- **Request logs:** kept by our hosting provider for a limited time, then deleted.
- **Backups:** deleted data stays in our database backups for up to 7 days, then it is gone.

We keep data longer only when the law requires it or to settle a dispute.

## 7. Where it is stored

Our providers in section 4 may store and process data outside Indonesia. We use them only for the purposes in this policy and take the steps the law requires to keep your data protected there.

## 8. Your rights

You can ask for a copy of your data, ask us to correct or delete it, withdraw consent you gave us, or object to how we use it. Some things you can do yourself in the console: change your project's message retention and delete linked numbers. To delete a project, an organization or your account, email us.

For anything else, email %CONTACT% from the address on your account. We may ask you to prove who you are. We answer within 3 x 24 hours, as Indonesian law requires.

If your messages were handled by one of our users, contact that user first, because they control that data. You can also complain to Indonesia's personal data protection authority, or to the authority where you live.

## 9. Security and breaches

We protect data with TLS in transit, encryption of stored secrets, hashing of API keys and passwords, separation between organizations inside the database, signed session cookies, rate limits, and activity logs of security and staff actions. No system is perfectly safe.

If a breach exposes your personal data, we tell you, and the authority where the law requires it, within 3 x 24 hours of finding it. If the breach touches chat data you control, we tell your organization's owners in the same time, so you can tell the people affected.

## 10. Cookies

%BRAND% uses only the cookies it needs: one that keeps you signed in, short-lived ones that protect sign-in and invite links, ones that remember your language and theme, and one that carries a short notice to the next page.

## 11. Children

%BRAND% is not for anyone under 18. We do not knowingly keep an account for a child. If you think a child has an account, tell us at %CONTACT% and we will delete it.

## 12. Changes

We may update this policy. Each version shows its date at the top of this page. When we make a change that matters, we email the address on your account.

## 13. Contact

Send privacy questions and requests to %CONTACT%.
