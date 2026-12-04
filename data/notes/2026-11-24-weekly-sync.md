# SentinAI weekly sync, 2026-11-24
Attendees: Param, Ravi, Asha, Meera

- Eval set is done (50 labeled risks). Severity agreement with the model is still low on supply risks.
- Decision: we keep the 3-level severity rubric for now and revisit after the regression check runs.
- Ravi will wire the regression check so every prompt change reruns the eval set, by Friday.
- Asha raised that SendGrid needs a verified sender domain before emails go out. Nobody owns the DNS change yet.
- Risk: if the domain is not verified this week, email delivery slips past the Dec 5 date. Mitigation: ship download-only first.
- Action: @Param to share the past-incident prompt draft with the team by Wednesday.
- Meera mentioned the second cohort wants to start Dec 12, which depends on email delivery working.
