<script setup lang="ts">
import LegalPage from '../components/LegalPage.vue'
</script>

<template>
  <LegalPage title="Privacy Policy" last-updated="28 November 2026">
    <p class="intro">
      This Privacy Policy explains how oglimmer.com / Oliver Zimpasser ("we", "our", "us")
      processes personal data when you use Time Tells at
      <a href="https://history.oglimmer.com">history.oglimmer.com</a>, including its MCP server
      for AI assistants (together the "Service"). It applies to all visitors, including readers of
      public timelines, and to all registered users.
    </p>

    <h2>1. Controller</h2>
    <p>
      Controller under Art. 4(7) GDPR:<br />
      Oliver Zimpasser, Berliner Str. 39a, 63110 Rodgau, Germany<br />
      Email: <a href="mailto:oglimmer@gmail.com">oglimmer@gmail.com</a>
    </p>

    <h2>2. Data We Process</h2>
    <ul>
      <li>
        Account data: your name, your email address and the user ID of your login account. We
        receive these from our login service when you sign in.
      </li>
      <li>
        Timeline content: the titles, descriptions, dates, summaries, stories and images of the
        timelines you create. We store them together with your user ID.
      </li>
      <li>
        AI assistant connections: if you connect an AI assistant (for example Claude) through the
        MCP server, we store the name of the client, your name, your email address, the time of
        the connection and the time it was last used. We store only hashes (one-way fingerprints)
        of access tokens, never the tokens themselves.
      </li>
      <li>
        Technical data: when an error occurs, or a sign-in is refused, our server logs the time,
        the request path and the error, which can include your email address.
      </li>
    </ul>
    <p>Readers of public timelines do not need an account. We do not store data about them.</p>

    <h2>3. Purposes and Legal Bases</h2>
    <ul>
      <li>
        Service provision (Art. 6(1)(b) GDPR): operating the Service, authentication, storing and
        publishing your timelines.
      </li>
      <li>
        Security, abuse prevention and troubleshooting (Art. 6(1)(f) GDPR): keeping the Service
        secure and fixing errors, using limited technical data.
      </li>
      <li>Legal obligations (Art. 6(1)(c) GDPR): complying with statutory requirements.</li>
    </ul>

    <h2>4. Sign-In</h2>
    <p>
      You sign in through our own login service at <code>id.oglimmer.de</code> (Keycloak, operated
      by us). If you sign in there with an external provider such as Google, Microsoft or Apple,
      that provider authenticates you under its own privacy policy and sends us your name, your
      email address and an account ID. We do not receive your password.
    </p>

    <h2>5. Cookies and Local Storage</h2>
    <p>
      The Service does not use analytics or advertising cookies, and it does not track you across
      other websites.
    </p>
    <ul>
      <li>
        Sign-in cookie (essential): while you sign in, a cookie holds a random value for 10 minutes
        to protect the sign-in against forgery.
      </li>
      <li>
        Session cookie (essential): after sign-in, a signed cookie holds your user ID, name and
        email address, so that you stay signed in. It expires after 7 days or when you sign out.
      </li>
      <li>
        The login service at <code>id.oglimmer.de</code> sets its own session cookies.
      </li>
      <li>
        Local storage (essential): the Create page remembers which setup tab you selected last. It
        contains no personal data.
      </li>
    </ul>
    <p>Readers of public timelines get no cookies from us.</p>

    <h2>6. Fonts</h2>
    <p>
      All fonts are served from our own server. Your browser does not connect to a third-party
      font service.
    </p>

    <h2>7. Public Timelines and Other Recipients</h2>
    <ul>
      <li>
        <strong>Public timelines.</strong> Every timeline is public. Anyone on the internet can read
        its title, description, events, stories and images. Your name and email address are not
        shown. Do not put personal data of other people in a timeline unless you are allowed to.
      </li>
      <li>
        <strong>Images from a URL.</strong> If you add an image from a web address, our server
        downloads it. The operator of that address receives our server's IP address.
      </li>
      <li>
        <strong>AI assistants.</strong> If you connect an AI assistant, the assistant and its
        provider (for example Anthropic for Claude) receive the timeline data the assistant reads or
        writes, under their own terms. You can remove a connection at any time on the Create page.
      </li>
    </ul>

    <h2>8. Recipients and Transfers</h2>
    <p>
      We do not sell your data. We run the Service, the database and the login service on
      infrastructure we operate. Where we use service providers, they act as processors under
      Art. 28 GDPR and process data only on our instructions. Apart from the recipients you choose
      (Section 7), we do not transfer data outside the EU/EEA.
    </p>

    <h2>9. Retention</h2>
    <ul>
      <li>Account data and timelines: retained until you delete them or your account.</li>
      <li>
        AI assistant connections: retained until you remove them. Access tokens expire after 1
        hour, refresh tokens after 30 days; expired tokens are deleted.
      </li>
      <li>Server logs: retained for a short period unless needed to investigate issues.</li>
    </ul>

    <h2>10. Security</h2>
    <p>
      We implement appropriate technical and organizational measures to protect your data. All
      connections to the Service use HTTPS. Session cookies are signed and cannot be read by
      scripts. No online service can guarantee absolute security.
    </p>

    <h2>11. Your Rights (EU/EEA)</h2>
    <p>
      You have the rights of access, rectification, erasure, restriction, portability, and
      objection (Art. 15–21 GDPR). Where processing is based on consent, you may withdraw consent
      at any time with effect for the future. You also have the right to lodge a complaint with a
      supervisory authority in Germany.
    </p>

    <h2>12. Deleting Your Data</h2>
    <p>
      You can delete your timelines, events and AI assistant connections at any time on the Create
      page. To delete your account and all its data, use "Delete account" at the bottom of the
      Create page. This deletes everything at once and cannot be undone. If you cannot log in, send
      an email to <a href="mailto:oglimmer@gmail.com">oglimmer@gmail.com</a> from the email address
      of your account.
    </p>

    <h2>13. Children</h2>
    <p>
      The Service is not intended for children under 16. Do not create an account if you are under
      16.
    </p>

    <h2>14. Changes to this Policy</h2>
    <p>
      We may update this Privacy Policy to reflect changes in our practices or legal requirements.
      The "Last updated" date reflects the effective date of the current version.
    </p>

    <h2>15. Contact</h2>
    <p>
      For privacy questions or requests, contact:
      <a href="mailto:oglimmer@gmail.com">oglimmer@gmail.com</a>.
    </p>
  </LegalPage>
</template>
