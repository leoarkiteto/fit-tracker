import React, { useState, useEffect, useCallback } from "react";
import {
  View,
  Text,
  StyleSheet,
  ScrollView,
  TouchableOpacity,
  ActivityIndicator,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { LinearGradient } from "expo-linear-gradient";
import { Ionicons } from "@expo/vector-icons";
import { useNavigation, useRoute, RouteProp } from "@react-navigation/native";
import { NativeStackNavigationProp } from "@react-navigation/native-stack";

import { useApp } from "../context/AppContext";
import { completedWorkoutsApi } from "../services/api";
import { Button, Card } from "../components";
import { formatDate, formatDuration, getFeedbackLabel } from "../utils";
import { colors, spacing, borderRadius, typography } from "../theme";
import { RootStackParamList } from "../navigation/types";
import { CompletedWorkoutDetail, MUSCLE_GROUPS, SessionSet } from "../types";

type ExecutionDetailScreenNavigationProp =
  NativeStackNavigationProp<RootStackParamList>;
type ExecutionDetailScreenRouteProp = RouteProp<
  RootStackParamList,
  "ExecutionDetail"
>;

const formatWeight = (weight: number | null): string =>
  weight === null ? "peso corporal" : `${weight} kg`;

// "Série 1 · 8 × 60 kg (planejado 10 × 60 kg)"
const formatSet = (set: SessionSet): string => {
  const actual = `${set.reps} × ${formatWeight(set.weight)}`;
  const planned =
    set.isExtra || set.plannedReps === null
      ? ""
      : ` (planejado ${set.plannedReps} × ${formatWeight(set.plannedWeight)})`;
  return `Série ${set.setNumber} · ${actual}${planned}`;
};

export const ExecutionDetailScreen: React.FC = () => {
  const navigation = useNavigation<ExecutionDetailScreenNavigationProp>();
  const route = useRoute<ExecutionDetailScreenRouteProp>();
  const { profileId } = useApp();
  const { executionId } = route.params;

  const [execution, setExecution] = useState<CompletedWorkoutDetail | null>(
    null
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!profileId) {
      setExecution(null);
      setError("Perfil não encontrado. Entre novamente.");
      setLoading(false);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      setExecution(await completedWorkoutsApi.getById(profileId, executionId));
    } catch (err) {
      setError(
        err instanceof Error && err.message
          ? err.message
          : "Não foi possível carregar a execução."
      );
    } finally {
      setLoading(false);
    }
  }, [profileId, executionId]);

  useEffect(() => {
    load();
  }, [load]);

  const backButton = (
    <TouchableOpacity
      onPress={() => navigation.goBack()}
      style={styles.backButton}
    >
      <Ionicons name="arrow-back" size={24} color={colors.white} />
    </TouchableOpacity>
  );

  if (loading || error || !execution) {
    return (
      <SafeAreaView style={styles.container}>
        <View style={styles.statusContainer}>
          {loading ? (
            <ActivityIndicator size="large" color={colors.primary} />
          ) : (
            <>
              <Text style={styles.errorText}>
                {error ?? "Execução não encontrada"}
              </Text>
              {/* Sem perfil, tentar de novo só repetiria o mesmo erro */}
              {profileId && <Button title="Tentar novamente" onPress={load} />}
              <Button
                title="Voltar"
                variant="outline"
                onPress={() => navigation.goBack()}
              />
            </>
          )}
        </View>
      </SafeAreaView>
    );
  }

  const feedback = execution.feedback;
  const exercises = [...execution.exercises].sort(
    (a, b) => a.position - b.position
  );

  return (
    <SafeAreaView style={styles.container} edges={["top"]}>
      <ScrollView showsVerticalScrollIndicator={false}>
        <LinearGradient
          colors={[colors.primary, colors.primaryLight]}
          start={{ x: 0, y: 0 }}
          end={{ x: 1, y: 1 }}
          style={styles.hero}
        >
          {backButton}
          <View style={styles.heroContent}>
            <Text style={styles.heroLabel}>Execução do treino</Text>
            <Text style={styles.heroTitle}>
              {formatDate(execution.completedAt)}
            </Text>
          </View>
          <View style={styles.heroStats}>
            <View style={styles.heroStat}>
              <Ionicons
                name="time-outline"
                size={20}
                color="rgba(255,255,255,0.8)"
              />
              <Text style={styles.heroStatValue}>
                {formatDuration(execution.durationSeconds)}
              </Text>
              <Text style={styles.heroStatLabel}>Duração</Text>
            </View>
            <View style={styles.heroStatDivider} />
            <View style={styles.heroStat}>
              <Ionicons
                name="happy-outline"
                size={20}
                color="rgba(255,255,255,0.8)"
              />
              <Text style={styles.heroStatValue}>
                {getFeedbackLabel(feedback)}
              </Text>
              <Text style={styles.heroStatLabel}>Feedback</Text>
            </View>
          </View>
        </LinearGradient>

        <View style={styles.section}>
          <Text style={styles.sectionTitle}>Exercícios</Text>

          {exercises.length === 0 ? (
            <Card style={styles.noDetailsCard}>
              <Ionicons
                name="information-circle-outline"
                size={22}
                color={colors.textSecondary}
              />
              <Text style={styles.noDetailsText}>
                Sem detalhes de séries para este treino.
              </Text>
            </Card>
          ) : (
            exercises.map((exercise) => {
              const group = MUSCLE_GROUPS.find(
                (g) => g.key === exercise.muscleGroup
              );
              const sets = [...exercise.sets].sort(
                (a, b) => a.setNumber - b.setNumber
              );

              return (
                <Card key={exercise.id} style={styles.exerciseCard}>
                  <View style={styles.exerciseHeader}>
                    <View
                      style={[
                        styles.groupDot,
                        { backgroundColor: group?.color || colors.primary },
                      ]}
                    />
                    <View style={styles.exerciseInfo}>
                      <Text style={styles.exerciseName}>{exercise.name}</Text>
                      <Text style={styles.exerciseGroup}>
                        {group?.label ?? exercise.muscleGroup}
                      </Text>
                    </View>
                    {exercise.skipped && (
                      <View style={styles.skippedBadge}>
                        <Text style={styles.skippedBadgeText}>pulado</Text>
                      </View>
                    )}
                  </View>

                  {!exercise.skipped &&
                    sets.map((set) => (
                      <View key={set.id} style={styles.setRow}>
                        <Text style={styles.setText}>{formatSet(set)}</Text>
                        {set.toFailure && (
                          <View style={styles.tag}>
                            <Text style={styles.tagText}>até a falha</Text>
                          </View>
                        )}
                        {set.isExtra && (
                          <View style={[styles.tag, styles.extraTag]}>
                            <Text style={[styles.tagText, styles.extraTagText]}>
                              extra
                            </Text>
                          </View>
                        )}
                      </View>
                    ))}
                </Card>
              );
            })
          )}
        </View>

        <View style={{ height: spacing.xxl }} />
      </ScrollView>
    </SafeAreaView>
  );
};

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.background,
  },
  statusContainer: {
    flex: 1,
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.lg,
    padding: spacing.lg,
  },
  errorText: {
    fontSize: typography.lg,
    color: colors.textSecondary,
    textAlign: "center",
  },
  hero: {
    paddingTop: spacing.md,
    paddingBottom: spacing.xl,
    paddingHorizontal: spacing.lg,
    borderBottomLeftRadius: borderRadius.xl,
    borderBottomRightRadius: borderRadius.xl,
  },
  backButton: {
    width: 40,
    height: 40,
    alignItems: "center",
    justifyContent: "center",
    backgroundColor: "rgba(255,255,255,0.2)",
    borderRadius: borderRadius.full,
  },
  heroContent: {
    marginTop: spacing.lg,
    marginBottom: spacing.xl,
  },
  heroLabel: {
    fontSize: typography.sm,
    color: "rgba(255,255,255,0.8)",
    marginBottom: spacing.xs,
  },
  heroTitle: {
    fontSize: typography.xxl,
    fontWeight: typography.bold,
    color: colors.white,
  },
  heroStats: {
    flexDirection: "row",
    justifyContent: "space-around",
    backgroundColor: "rgba(255,255,255,0.15)",
    borderRadius: borderRadius.lg,
    paddingVertical: spacing.md,
  },
  heroStat: {
    alignItems: "center",
    gap: spacing.xs,
  },
  heroStatValue: {
    fontSize: typography.xl,
    fontWeight: typography.bold,
    color: colors.white,
  },
  heroStatLabel: {
    fontSize: typography.xs,
    color: "rgba(255,255,255,0.7)",
  },
  heroStatDivider: {
    width: 1,
    backgroundColor: "rgba(255,255,255,0.2)",
  },
  section: {
    paddingHorizontal: spacing.lg,
    marginTop: spacing.lg,
  },
  sectionTitle: {
    fontSize: typography.lg,
    fontWeight: typography.bold,
    color: colors.textPrimary,
    marginBottom: spacing.md,
  },
  noDetailsCard: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
  },
  noDetailsText: {
    flex: 1,
    fontSize: typography.md,
    color: colors.textSecondary,
  },
  exerciseCard: {
    marginBottom: spacing.sm,
  },
  exerciseHeader: {
    flexDirection: "row",
    alignItems: "center",
  },
  groupDot: {
    width: 12,
    height: 12,
    borderRadius: borderRadius.full,
  },
  exerciseInfo: {
    flex: 1,
    marginLeft: spacing.md,
  },
  exerciseName: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.textPrimary,
  },
  exerciseGroup: {
    fontSize: typography.sm,
    color: colors.textSecondary,
    marginTop: spacing.xs,
  },
  skippedBadge: {
    backgroundColor: colors.surfaceSecondary,
    paddingHorizontal: spacing.sm,
    paddingVertical: spacing.xs,
    borderRadius: borderRadius.full,
  },
  skippedBadgeText: {
    fontSize: typography.xs,
    fontWeight: typography.semibold,
    color: colors.textSecondary,
  },
  setRow: {
    flexDirection: "row",
    alignItems: "center",
    flexWrap: "wrap",
    gap: spacing.sm,
    marginTop: spacing.sm,
  },
  setText: {
    fontSize: typography.sm,
    color: colors.textPrimary,
  },
  tag: {
    backgroundColor: `${colors.error}15`,
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
    borderRadius: borderRadius.full,
  },
  tagText: {
    fontSize: typography.xs,
    fontWeight: typography.semibold,
    color: colors.error,
  },
  extraTag: {
    backgroundColor: `${colors.primary}15`,
  },
  extraTagText: {
    color: colors.primary,
  },
});
