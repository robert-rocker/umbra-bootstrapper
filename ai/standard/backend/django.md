# Django

- Scope: `**/views.py`, `**/models.py`, `**/serializers.py`, `**/forms.py`, `**/migrations/*.py`, `**/settings*.py`.
- Sources: Django 6.1.3 (https://pypi.org/pypi/django/json, fetched 2026-11-03); Python 3.15.2 (https://endoflife.date/api/python.json, secondary, fetched 2026-11-03); reference docs https://docs.djangoproject.com (not fetched).

## Reject the PR

- **BE-DJANGO-01** (django-validation) Input goes through a Form or a serializer (`is_valid()` before use); no `request.POST[...]` used directly.
- **BE-DJANGO-02** (django-queries) Querysets that cross relations use `select_related`/`prefetch_related`; list views paginate.
- **BE-DJANGO-03** (django-migrations) Every model change has a migration in the PR; data migrations are separate and reversible.
- **BE-DJANGO-04** (django-settings) `DEBUG`, `SECRET_KEY`, database URLs and allowed hosts come from the environment; `manage.py check --deploy` passes for production settings.

## Verify

- `python manage.py makemigrations --check --dry-run` is clean; pytest-django tests pass.
