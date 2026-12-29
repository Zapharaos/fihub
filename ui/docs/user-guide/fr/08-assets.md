# 8. Actifs

## Liste (`/dashboard/assets`)

Tous les actifs que vous détenez, sur l'ensemble de vos comptes : un graphique qui compare leur valeur ou leur performance (voir [Graphiques du portefeuille](04-accounts-and-brokers.md#graphiques-du-portefeuille)), nombre d'actifs détenus, répartition **par actif** et **par classe d'actif**, et **détail par compte**. Recherche par symbole ou nom.

Types d'actifs : Crypto, Action, ETF, Fonds, Obligation, Liquidités, Autre.

## Détail d'un actif (`/dashboard/assets/:id`)

- **Source des cours** : Yahoo Finance, CoinGecko, Manuel ou Aucun cours ; date du dernier cours ; bouton **Actualiser les cours**.
- **Historique des cours** sur la période choisie, ajusté des [divisions d'actions](05-transactions.md#divisions-dactions-splits).
- **Cours manuels** : pour un actif sans données de marché (fonds euros, actif non coté…), saisissez sa valeur à une date (date + cours). Sans cours, Fihub utilise le dernier prix de transaction.
- **Coefficient de prix** : un actif non coté peut suivre le cours d'un actif coté, par ex. un fonds d'actionnariat salarié qui suit l'action de l'entreprise. À la [création de l'actif](05-transactions.md), choisissez le cours dans **Suivre le cours de** et saisissez le coefficient : valeur d'une part ÷ cours de l'action le même jour, les deux dans la même devise. Vous gardez votre vrai nombre de parts et l'historique est converti dans votre devise. La valeur est une estimation : vérifiez le coefficient de temps en temps, et après une division de l'action. Seul un administrateur peut le modifier ensuite ; l'historique des cours est alors recalculé.
- **Nom personnalisé** : alias lisible (ex. « PEA S&P 500 ») via **Donner un nom / Renommer / Retirer le nom**.
- **Logo** : URL https vers une image carrée (PNG, SVG, WebP).
- **Pays** (code ISO 3166-1, ex. FR) : pays de l'émetteur ou domicile du fonds ; utilisé pour la répartition par pays.
