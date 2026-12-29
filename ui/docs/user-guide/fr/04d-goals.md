# 4 quater. Objectifs (`/dashboard/goals`)

Fixez un montant à atteindre avant une date, voyez où vous en êtes, combien épargner chaque mois, et une projection.

## Ajouter un objectif

- **Montant et date cibles** : le montant est en monnaie d'aujourd'hui. La date est à 60 ans au plus.
- **Épargne mensuelle** : laissez vide pour utiliser la moyenne de vos versements moins vos retraits sur les derniers mois complets (12 au plus). Le mois de vos premières données est ignoré, car il contient ce que vous aviez déjà. Un gros virement ponctuel, ou un compte ajouté plus tard avec son solde, augmente cette moyenne : saisissez votre propre montant si elle semble fausse.
- **Rendement annuel attendu** : 4 % par défaut. C'est une hypothèse, à vous de la choisir. Fihub ne la déduit jamais de vos performances passées, ce qui serait trompeur sur un historique court.
- **Inflation annuelle** : 2 % par défaut. Elle est retirée du rendement.
- **Comptes** : tous, y compris ceux que vous ajouterez plus tard, ou seulement ceux que vous choisissez. Si tous les comptes choisis sont supprimés, l'objectif ne compte plus rien tant que vous n'en choisissez pas d'autres.

## Lire un objectif

- **Épargne mensuelle nécessaire** : ce qui atteint la cible à temps dans le scénario central.
- **Statut** : **Atteint** (la valeur actuelle est au moins égale à la cible), **En bonne voie** (votre épargne mensuelle suffit dans le scénario central), **En retard** (elle ne suffit pas), **Date dépassée** (la cible n'a pas été atteinte à temps).
- **Trois scénarios** : **Central** utilise le rendement saisi, **Prudent** 2 points de moins et **Optimiste** 2 points de plus. La ligne en pointillés est la cible.

Ce sont des hypothèses, et non une prévision ni un conseil en investissement : les marchés ne montent pas régulièrement, et la valeur peut finir sous le scénario prudent.

## Bon à savoir

- Les montants sont en monnaie d'aujourd'hui, et l'épargne mensuelle est supposée suivre l'inflation : 500 € par mois, c'est un peu plus chaque année.
- [L'immobilier et les prêts](04c-property-and-loans.md) ne sont pas comptés : un objectif ne compte que vos comptes.
- Les impôts et les frais futurs ne sont pas déduits.
- Un objectif dans une autre devise est converti au dernier taux connu.
- Les objectifs font partie de la sauvegarde de **Profil > Données**. Quand vous la restaurez, ceux que vous avez déjà (même nom et même date) sont conservés tels quels.
